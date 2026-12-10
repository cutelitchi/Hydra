package agent

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/cutelitchi/Hydra/internal/agent/collector"
	"github.com/cutelitchi/Hydra/pkg/model"
	"github.com/cutelitchi/Hydra/pkg/version"
)

type Options struct {
	ManagerURL       string
	RemoteWriteURL   string
	Token            string
	Group            string
	Biz              string
	Env              string
	MetricsAddr      string // e.g. ":9100" for optional Pull mode
	DockerSocket     string
	IdentityFile     string
	DisableFlagFile  string // local emergency kill-switch, e.g. /etc/hydra-agent/disable
	BufferCapacity   int
	HeartbeatSeconds int
}

type Agent struct {
	opts     Options
	identity HostIdentity
	manager  *ManagerClient
	writer   *RemoteWriter
	buffer   *RingBuffer

	hostCol   *collector.HostCollector
	dockerCol *collector.DockerCollector
	probeCol  *collector.ProbeCollector
	selfCol   *collector.SelfCollector

	mu            sync.RWMutex
	cfg           model.CollectConfig
	paused        bool
	degradedLevel int // 0=normal, 1=degraded, 2=minimal
	localDisabled bool
	commonLabels  map[string]string
}

func New(opts Options) *Agent {
	if opts.Group == "" {
		opts.Group = "default"
	}
	if opts.Biz == "" {
		opts.Biz = "default"
	}
	if opts.Env == "" {
		opts.Env = "dev"
	}
	if opts.HeartbeatSeconds <= 0 {
		opts.HeartbeatSeconds = 15
	}

	id := LoadOrCreateIdentity(opts.IdentityFile)
	cfg := model.DefaultCollectConfig()

	a := &Agent{
		opts:      opts,
		identity:  id,
		manager:   NewManagerClient(opts.ManagerURL, opts.Token),
		writer:    NewRemoteWriter(opts.RemoteWriteURL),
		buffer:    NewRingBuffer(opts.BufferCapacity),
		hostCol:   &collector.HostCollector{},
		dockerCol: collector.NewDockerCollector(opts.DockerSocket, cfg.MaxContainers),
		probeCol:  &collector.ProbeCollector{Targets: cfg.Probes},
		selfCol:   collector.NewSelfCollector(),
		cfg:       cfg,
		commonLabels: map[string]string{
			"agent_id": id.AgentID,
			"host":     id.Hostname,
			"ip":       id.IP,
			"biz":      opts.Biz,
			"env":      opts.Env,
		},
	}
	return a
}

func (a *Agent) Run(ctx context.Context) error {
	log.Printf("[hydra-agent] starting %s agent_id=%s host=%s ip=%s",
		version.Version, a.identity.AgentID, a.identity.Hostname, a.identity.IP)

	// Optional Pull endpoint (/metrics)
	if a.opts.MetricsAddr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/metrics", a.writer.ServeMetrics)
		mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
		})
		srv := &http.Server{Addr: a.opts.MetricsAddr, Handler: mux}
		go func() {
			log.Printf("[hydra-agent] pull /metrics listening on %s", a.opts.MetricsAddr)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("[hydra-agent] metrics server error: %v", err)
			}
		}()
		go func() {
			<-ctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
		}()
	}

	// Register with Manager (non-fatal if manager is temporarily unreachable)
	a.register(ctx)

	// Initial collect + heartbeat right away so UI/Grafana show data immediately
	a.collectAndPush(ctx)
	a.sendHeartbeat(ctx)

	hbTicker := time.NewTicker(time.Duration(a.opts.HeartbeatSeconds) * time.Second)
	defer hbTicker.Stop()

	for {
		interval := a.effectiveInterval()
		select {
		case <-ctx.Done():
			log.Printf("[hydra-agent] shutting down cleanly")
			return nil
		case <-hbTicker.C:
			a.sendHeartbeat(ctx)
		case <-time.After(interval):
			a.collectAndPush(ctx)
		}
	}
}

func (a *Agent) register(ctx context.Context) {
	resp, err := a.manager.Register(ctx, model.RegisterRequest{
		AgentID:  a.identity.AgentID,
		Hostname: a.identity.Hostname,
		IP:       a.identity.IP,
		OS:       a.identity.OS,
		Arch:     a.identity.Arch,
		Version:  version.Version,
		Group:    a.opts.Group,
		Tags:     map[string]string{"biz": a.opts.Biz, "env": a.opts.Env},
	})
	if err != nil {
		log.Printf("[hydra-agent] register failed (will retry via heartbeat): %v", err)
		return
	}
	if resp != nil && resp.OK {
		a.applyConfig(resp.Config)
		log.Printf("[hydra-agent] registered with manager, config_version=%d", resp.Config.Version)
	}
}

func (a *Agent) applyConfig(cfg model.CollectConfig) {
	// Safety floor: never allow interval < 15s
	if cfg.IntervalSec < 15 {
		cfg.IntervalSec = 15
	}
	if cfg.PluginTimeout <= 0 || cfg.PluginTimeout > 10 {
		cfg.PluginTimeout = 3
	}
	if cfg.MaxContainers <= 0 {
		cfg.MaxContainers = 200
	}
	if cfg.MaxSamplesBatch <= 0 {
		cfg.MaxSamplesBatch = 5000
	}

	a.mu.Lock()
	a.cfg = cfg
	a.dockerCol.MaxContainers = cfg.MaxContainers
	a.probeCol.Targets = cfg.Probes
	a.mu.Unlock()
}

func (a *Agent) checkLocalDisableFile() bool {
	if a.opts.DisableFlagFile == "" {
		return false
	}
	_, err := os.Stat(a.opts.DisableFlagFile)
	return err == nil
}

func (a *Agent) effectiveInterval() time.Duration {
	a.mu.RLock()
	sec := a.cfg.IntervalSec
	degraded := a.degradedLevel
	a.mu.RUnlock()

	if sec < 15 {
		sec = 15
	}
	if degraded == 1 {
		sec *= 2 // degrade: double interval
	} else if degraded >= 2 {
		sec *= 4 // minimal mode
	}
	return time.Duration(sec) * time.Second
}

func (a *Agent) evaluateHostPressure() int {
	cpuPct := a.hostCol.LastCPUUsagePercent
	memAvail := a.hostCol.LastMemAvailPercent
	if memAvail == 0 {
		memAvail = 100 // not yet sampled
	}
	if cpuPct >= 95.0 || memAvail <= 5.0 {
		return 2 // minimal mode
	}
	if cpuPct >= 85.0 || memAvail <= 10.0 {
		return 1 // degraded mode
	}
	return 0
}

func (a *Agent) collectAndPush(ctx context.Context) {
	localDisabled := a.checkLocalDisableFile()
	a.mu.Lock()
	a.localDisabled = localDisabled
	paused := a.paused
	cfg := a.cfg
	a.mu.Unlock()

	if localDisabled {
		log.Printf("[hydra-agent] local disable flag %s present; skipping collection", a.opts.DisableFlagFile)
		return
	}
	if paused {
		log.Printf("[hydra-agent] paused by manager; skipping collection")
		return
	}

	timeout := time.Duration(cfg.PluginTimeout) * time.Second
	var batch []model.MetricSample
	now := time.Now().UnixMilli()

	// Always collect self metrics first (for accountability / self-proof)
	selfSamples, selfDur, _ := collector.RunSafe(ctx, a.selfCol, timeout)
	batch = append(batch, selfSamples...)
	batch = append(batch, model.MetricSample{
		Name: "hydra_agent_gather_duration_seconds", Labels: map[string]string{"collector": "self"},
		Value: selfDur.Seconds(), Timestamp: now,
	})

	// Host OS metrics
	if cfg.EnableHost {
		s, dur, err := collector.RunSafe(ctx, a.hostCol, timeout)
		if err != nil {
			log.Printf("[hydra-agent] host collector error: %v", err)
		} else {
			batch = append(batch, s...)
		}
		batch = append(batch, model.MetricSample{
			Name: "hydra_agent_gather_duration_seconds", Labels: map[string]string{"collector": "host"},
			Value: dur.Seconds(), Timestamp: now,
		})
	}

	// Host pressure auto-degradation (Line 3 safety defense)
	degraded := a.evaluateHostPressure()
	a.mu.Lock()
	if degraded != a.degradedLevel {
		log.Printf("[hydra-agent] pressure level changed: %d -> %d (host_cpu=%.1f%%, mem_avail=%.1f%%)",
			a.degradedLevel, degraded, a.hostCol.LastCPUUsagePercent, a.hostCol.LastMemAvailPercent)
		a.degradedLevel = degraded
	}
	a.mu.Unlock()

	// Heavy collectors (Docker & Probes) are skipped automatically when host is under pressure
	if degraded == 0 {
		if cfg.EnableDocker {
			s, dur, err := collector.RunSafe(ctx, a.dockerCol, timeout)
			if err != nil {
				log.Printf("[hydra-agent] docker collector error: %v", err)
			} else {
				batch = append(batch, s...)
			}
			batch = append(batch, model.MetricSample{
				Name: "hydra_agent_gather_duration_seconds", Labels: map[string]string{"collector": "docker"},
				Value: dur.Seconds(), Timestamp: now,
			})
		}

		if cfg.EnableProbe && len(cfg.Probes) > 0 {
			s, dur, err := collector.RunSafe(ctx, a.probeCol, timeout)
			if err != nil {
				log.Printf("[hydra-agent] probe collector error: %v", err)
			} else {
				batch = append(batch, s...)
			}
			batch = append(batch, model.MetricSample{
				Name: "hydra_agent_gather_duration_seconds", Labels: map[string]string{"collector": "probe"},
				Value: dur.Seconds(), Timestamp: now,
			})
		}
	}

	batch = append(batch,
		model.MetricSample{Name: "hydra_agent_degraded", Value: float64(degraded), Timestamp: now},
		model.MetricSample{Name: "hydra_agent_buffer_dropped_total", Value: float64(a.buffer.DroppedTotal()), Timestamp: now},
	)

	// Cap single-cycle samples to prevent abnormal volume spikes
	if len(batch) > cfg.MaxSamplesBatch {
		batch = batch[:cfg.MaxSamplesBatch]
	}

	// Attach common labels to every sample
	for i := range batch {
		merged := make(map[string]string, len(a.commonLabels)+len(batch[i].Labels))
		for k, v := range a.commonLabels {
			merged[k] = v
		}
		for k, v := range batch[i].Labels {
			merged[k] = v
		}
		batch[i].Labels = merged
	}

	a.writer.UpdateLatest(batch)
	a.buffer.Push(batch)

	// Flush bounded buffer to VictoriaMetrics / Prometheus remote_write
	toSend := a.buffer.Drain(cfg.MaxSamplesBatch)
	if len(toSend) > 0 {
		if err := a.writer.Write(ctx, toSend); err != nil {
			log.Printf("[hydra-agent] remote_write failed (%d samples re-buffered): %v", len(toSend), err)
			a.buffer.Push(toSend)
		}
	}
}

func (a *Agent) sendHeartbeat(ctx context.Context) {
	a.mu.RLock()
	cfgVer := a.cfg.Version
	paused := a.paused
	degraded := a.degradedLevel
	localDisabled := a.localDisabled
	a.mu.RUnlock()

	resp, err := a.manager.Heartbeat(ctx, model.HeartbeatRequest{
		AgentID:        a.identity.AgentID,
		Hostname:       a.identity.Hostname,
		IP:             a.identity.IP,
		Version:        version.Version,
		ConfigVersion:  cfgVer,
		Paused:         paused,
		DegradedLevel:  degraded,
		SelfCPUPercent: a.selfCol.LastCPUPercent,
		SelfMemMB:      float64(a.selfCol.LastMemRSSBytes) / 1024.0 / 1024.0,
		DroppedSamples: a.buffer.DroppedTotal(),
		LocalDisabled:  localDisabled,
	})
	if err != nil {
		log.Printf("[hydra-agent] heartbeat error: %v", err)
		return
	}
	if resp == nil || !resp.OK {
		return
	}

	// Apply remote pause/resume command immediately
	wantPaused := resp.DesiredState == "paused"
	a.mu.Lock()
	if wantPaused != a.paused {
		log.Printf("[hydra-agent] remote state changed: paused=%v -> %v", a.paused, wantPaused)
		a.paused = wantPaused
	}
	a.mu.Unlock()

	// Hot-reload config if version changed (no restart needed)
	if resp.ConfigVersion > 0 && resp.ConfigVersion != cfgVer {
		if newCfg, err := a.manager.FetchConfig(ctx, a.identity.AgentID); err == nil && newCfg != nil {
			a.applyConfig(*newCfg)
			log.Printf("[hydra-agent] hot-reloaded config v%d -> v%d", cfgVer, newCfg.Version)
		}
	}
}

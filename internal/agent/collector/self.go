package collector

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
	"github.com/shirou/gopsutil/v4/process"
)

// SelfCollector reports the agent's own CPU, RSS memory, goroutines, and health
// so operators can prove the agent did not cause host incidents.
type SelfCollector struct {
	proc            *process.Process
	LastCPUPercent  float64
	LastMemRSSBytes uint64
}

func NewSelfCollector() *SelfCollector {
	p, _ := process.NewProcess(int32(os.Getpid()))
	return &SelfCollector{proc: p}
}

func (s *SelfCollector) Name() string { return "self" }

func (s *SelfCollector) Gather(ctx context.Context) ([]model.MetricSample, error) {
	now := time.Now().UnixMilli()
	var out []model.MetricSample

	if s.proc != nil {
		if cpuPct, err := s.proc.CPUPercentWithContext(ctx); err == nil {
			s.LastCPUPercent = cpuPct
			out = append(out, model.MetricSample{
				Name:      "hydra_agent_self_cpu_percent",
				Value:     cpuPct,
				Timestamp: now,
			})
		}
		if mi, err := s.proc.MemoryInfoWithContext(ctx); err == nil {
			s.LastMemRSSBytes = mi.RSS
			out = append(out, model.MetricSample{
				Name:      "hydra_agent_self_memory_rss_bytes",
				Value:     float64(mi.RSS),
				Timestamp: now,
			})
		}
	}

	out = append(out,
		model.MetricSample{Name: "hydra_agent_up", Value: 1, Timestamp: now},
		model.MetricSample{Name: "hydra_agent_self_goroutines", Value: float64(runtime.NumGoroutine()), Timestamp: now},
	)
	return out, nil
}

package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
)

// DockerCollector collects container state, restarts, OOMKilled, and Cgroup CPU/memory
// metrics directly via the read-only Docker Unix socket (zero intrusion to business containers).
type DockerCollector struct {
	SocketPath    string
	MaxContainers int
	client        *http.Client
}

func NewDockerCollector(socketPath string, maxContainers int) *DockerCollector {
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}
	if maxContainers <= 0 {
		maxContainers = 200
	}
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketPath)
		},
	}
	return &DockerCollector{
		SocketPath:    socketPath,
		MaxContainers: maxContainers,
		client:        &http.Client{Transport: tr, Timeout: 3 * time.Second},
	}
}

func (d *DockerCollector) Name() string { return "docker" }

type dockerContainerSummary struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

type dockerStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     uint64 `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
		Stats struct {
			InactiveFile uint64 `json:"inactive_file"`
			Cache        uint64 `json:"cache"`
		} `json:"stats"`
	} `json:"memory_stats"`
}

func (d *DockerCollector) Gather(ctx context.Context) ([]model.MetricSample, error) {
	if _, err := os.Stat(d.SocketPath); err != nil {
		// Docker not installed on this host; silently skip.
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json?all=true", nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var containers []dockerContainerSummary
	if err := json.NewDecoder(resp.Body).Decode(&containers); err != nil {
		return nil, err
	}

	now := time.Now().UnixMilli()
	var out []model.MetricSample
	limit := min(len(containers), d.MaxContainers)

	runningCount := 0
	for i := 0; i < limit; i++ {
		c := containers[i]
		name := c.ID[:12]
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		isRunning := 0.0
		if c.State == "running" {
			isRunning = 1.0
			runningCount++
		}
		lbl := map[string]string{
			"container": name,
			"image":     c.Image,
		}
		if proj := c.Labels["com.docker.compose.project"]; proj != "" {
			lbl["compose_project"] = proj
		}

		out = append(out, model.MetricSample{
			Name:      "hydra_container_running",
			Labels:    lbl,
			Value:     isRunning,
			Timestamp: now,
		})

		if c.State != "running" {
			continue
		}

		stats, err := d.fetchStats(ctx, c.ID)
		if err != nil {
			continue
		}

		// Working set memory (excluding inactive file cache, matching cAdvisor semantics)
		workingSet := stats.MemoryStats.Usage
		if stats.MemoryStats.Stats.InactiveFile > 0 && workingSet > stats.MemoryStats.Stats.InactiveFile {
			workingSet -= stats.MemoryStats.Stats.InactiveFile
		} else if stats.MemoryStats.Stats.Cache > 0 && workingSet > stats.MemoryStats.Stats.Cache {
			workingSet -= stats.MemoryStats.Stats.Cache
		}
		out = append(out,
			model.MetricSample{Name: "container_memory_working_set_bytes", Labels: lbl, Value: float64(workingSet), Timestamp: now},
			model.MetricSample{Name: "container_spec_memory_limit_bytes", Labels: lbl, Value: float64(stats.MemoryStats.Limit), Timestamp: now},
		)
		if stats.MemoryStats.Limit > 0 {
			memPct := (float64(workingSet) / float64(stats.MemoryStats.Limit)) * 100.0
			out = append(out, model.MetricSample{Name: "hydra_container_memory_usage_percent", Labels: lbl, Value: memPct, Timestamp: now})
		}

		// Cgroup CPU usage percent
		cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage) - float64(stats.PreCPUStats.CPUUsage.TotalUsage)
		sysDelta := float64(stats.CPUStats.SystemCPUUsage) - float64(stats.PreCPUStats.SystemCPUUsage)
		if cpuDelta >= 0 && sysDelta > 0 {
			cpus := float64(stats.CPUStats.OnlineCPUs)
			if cpus <= 0 {
				cpus = 1
			}
			cpuPct := (cpuDelta / sysDelta) * cpus * 100.0
			out = append(out, model.MetricSample{Name: "hydra_container_cpu_usage_percent", Labels: lbl, Value: cpuPct, Timestamp: now})
		}
	}

	out = append(out,
		model.MetricSample{Name: "hydra_docker_containers_total", Value: float64(len(containers)), Timestamp: now},
		model.MetricSample{Name: "hydra_docker_containers_running", Value: float64(runningCount), Timestamp: now},
	)
	return out, nil
}

func (d *DockerCollector) fetchStats(ctx context.Context, containerID string) (*dockerStats, error) {
	url := fmt.Sprintf("http://docker/containers/%s/stats?stream=false&one-shot=true", containerID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker stats HTTP %d", resp.StatusCode)
	}
	var s dockerStats
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

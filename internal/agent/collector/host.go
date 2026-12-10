package collector

import (
	"context"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

// HostCollector collects standard OS CPU, memory, load, disk, and network metrics.
type HostCollector struct {
	LastCPUUsagePercent  float64
	LastMemAvailPercent  float64
}

func (h *HostCollector) Name() string { return "host" }

func (h *HostCollector) Gather(ctx context.Context) ([]model.MetricSample, error) {
	now := time.Now().UnixMilli()
	var out []model.MetricSample

	// CPU utilization (%)
	if percents, err := cpu.PercentWithContext(ctx, 200*time.Millisecond, false); err == nil && len(percents) > 0 {
		h.LastCPUUsagePercent = percents[0]
		out = append(out, model.MetricSample{
			Name:      "hydra_host_cpu_usage_percent",
			Value:     percents[0],
			Timestamp: now,
		})
	}

	// Memory
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		availPct := 100.0 - vm.UsedPercent
		h.LastMemAvailPercent = availPct
		out = append(out,
			model.MetricSample{Name: "hydra_host_memory_used_percent", Value: vm.UsedPercent, Timestamp: now},
			model.MetricSample{Name: "node_memory_MemTotal_bytes", Value: float64(vm.Total), Timestamp: now},
			model.MetricSample{Name: "node_memory_MemAvailable_bytes", Value: float64(vm.Available), Timestamp: now},
		)
	}

	// Load average
	if avg, err := load.AvgWithContext(ctx); err == nil {
		out = append(out,
			model.MetricSample{Name: "node_load1", Value: avg.Load1, Timestamp: now},
			model.MetricSample{Name: "node_load5", Value: avg.Load5, Timestamp: now},
			model.MetricSample{Name: "node_load15", Value: avg.Load15, Timestamp: now},
		)
	}

	// Root filesystem usage
	if usage, err := disk.UsageWithContext(ctx, "/"); err == nil {
		out = append(out,
			model.MetricSample{Name: "node_filesystem_size_bytes", Labels: map[string]string{"mountpoint": "/"}, Value: float64(usage.Total), Timestamp: now},
			model.MetricSample{Name: "node_filesystem_avail_bytes", Labels: map[string]string{"mountpoint": "/"}, Value: float64(usage.Free), Timestamp: now},
			model.MetricSample{Name: "hydra_host_disk_used_percent", Labels: map[string]string{"mountpoint": "/"}, Value: usage.UsedPercent, Timestamp: now},
		)
	}

	// Network counters (aggregate non-loopback)
	if ios, err := gnet.IOCountersWithContext(ctx, true); err == nil {
		for _, io := range ios {
			if io.Name == "lo" || io.Name == "lo0" {
				continue
			}
			lbl := map[string]string{"device": io.Name}
			out = append(out,
				model.MetricSample{Name: "node_network_receive_bytes_total", Labels: lbl, Value: float64(io.BytesRecv), Timestamp: now},
				model.MetricSample{Name: "node_network_transmit_bytes_total", Labels: lbl, Value: float64(io.BytesSent), Timestamp: now},
				model.MetricSample{Name: "node_network_receive_drop_total", Labels: lbl, Value: float64(io.Dropin), Timestamp: now},
				model.MetricSample{Name: "node_network_transmit_drop_total", Labels: lbl, Value: float64(io.Dropout), Timestamp: now},
			)
		}
	}

	return out, nil
}

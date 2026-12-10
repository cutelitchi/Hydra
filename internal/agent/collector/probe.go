package collector

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
)

// ProbeCollector runs lightweight HTTP / TCP business health probes.
type ProbeCollector struct {
	Targets []model.ProbeTarget
}

func (p *ProbeCollector) Name() string { return "probe" }

func (p *ProbeCollector) Gather(ctx context.Context) ([]model.MetricSample, error) {
	now := time.Now().UnixMilli()
	var out []model.MetricSample

	for _, t := range p.Targets {
		timeout := time.Duration(t.Timeout) * time.Second
		if timeout <= 0 || timeout > 5*time.Second {
			timeout = 3 * time.Second
		}
		lbl := map[string]string{
			"probe":  t.Name,
			"type":   t.Type,
			"target": t.Target,
		}
		start := time.Now()
		success := 0.0

		switch t.Type {
		case "http":
			cli := &http.Client{Timeout: timeout}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.Target, nil)
			if err == nil {
				resp, err := cli.Do(req)
				if err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode >= 200 && resp.StatusCode < 400 {
						success = 1.0
					}
					out = append(out, model.MetricSample{
						Name:      "hydra_probe_http_status_code",
						Labels:    lbl,
						Value:     float64(resp.StatusCode),
						Timestamp: now,
					})
				}
			}
		case "tcp":
			d := net.Dialer{Timeout: timeout}
			conn, err := d.DialContext(ctx, "tcp", t.Target)
			if err == nil {
				_ = conn.Close()
				success = 1.0
			}
		}

		out = append(out,
			model.MetricSample{Name: "hydra_probe_success", Labels: lbl, Value: success, Timestamp: now},
			model.MetricSample{Name: "hydra_probe_duration_seconds", Labels: lbl, Value: time.Since(start).Seconds(), Timestamp: now},
		)
	}
	return out, nil
}

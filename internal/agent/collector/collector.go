package collector

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
)

// Collector is the unified plugin interface for all Hydra collectors.
type Collector interface {
	Name() string
	Gather(ctx context.Context) ([]model.MetricSample, error)
}

// RunSafe executes a collector with strict timeout and panic isolation so a broken
// or slow plugin can never stall or crash the agent.
func RunSafe(parent context.Context, c Collector, timeout time.Duration) (samples []model.MetricSample, duration time.Duration, err error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	start := time.Now()
	type result struct {
		samples []model.MetricSample
		err     error
	}
	ch := make(chan result, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- result{err: fmt.Errorf("collector %s panic: %v", c.Name(), r)}
			}
		}()
		s, e := c.Gather(ctx)
		ch <- result{samples: s, err: e}
	}()

	select {
	case res := <-ch:
		return res.samples, time.Since(start), res.err
	case <-ctx.Done():
		log.Printf("[collector:%s] timed out after %v", c.Name(), timeout)
		return nil, time.Since(start), ctx.Err()
	}
}

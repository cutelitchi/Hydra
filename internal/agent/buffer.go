package agent

import (
	"sync"
	"sync/atomic"

	"github.com/cutelitchi/Hydra/pkg/model"
)

// RingBuffer is a bounded in-memory queue.
// When full (e.g., backend outage), oldest samples are dropped FIFO so the agent
// never exhausts host memory or writes to business disks.
type RingBuffer struct {
	mu      sync.Mutex
	cap     int
	items   []model.MetricSample
	dropped atomic.Int64
}

func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = 20000
	}
	return &RingBuffer{
		cap:   capacity,
		items: make([]model.MetricSample, 0, min(capacity, 2048)),
	}
}

func (b *RingBuffer) Push(samples []model.MetricSample) {
	if len(samples) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(samples) >= b.cap {
		dropCount := int64(len(b.items) + (len(samples) - b.cap))
		b.dropped.Add(dropCount)
		b.items = append(b.items[:0], samples[len(samples)-b.cap:]...)
		return
	}

	overflow := len(b.items) + len(samples) - b.cap
	if overflow > 0 {
		b.dropped.Add(int64(overflow))
		copy(b.items, b.items[overflow:])
		b.items = b.items[:len(b.items)-overflow]
	}
	b.items = append(b.items, samples...)
}

func (b *RingBuffer) Drain(maxBatch int) []model.MetricSample {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.items) == 0 {
		return nil
	}
	n := len(b.items)
	if maxBatch > 0 && n > maxBatch {
		n = maxBatch
	}
	out := make([]model.MetricSample, n)
	copy(out, b.items[:n])
	copy(b.items, b.items[n:])
	b.items = b.items[:len(b.items)-n]
	return out
}

func (b *RingBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.items)
}

func (b *RingBuffer) DroppedTotal() int64 {
	return b.dropped.Load()
}

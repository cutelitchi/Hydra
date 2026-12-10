package agent

import (
	"testing"

	"github.com/cutelitchi/Hydra/pkg/model"
)

func TestRingBufferBoundedFIFO(t *testing.T) {
	buf := NewRingBuffer(3)
	buf.Push([]model.MetricSample{
		{Name: "m1", Value: 1, Timestamp: 1000},
		{Name: "m2", Value: 2, Timestamp: 2000},
		{Name: "m3", Value: 3, Timestamp: 3000},
		{Name: "m4", Value: 4, Timestamp: 4000},
	})
	if buf.Len() != 3 {
		t.Fatalf("expected len 3, got %d", buf.Len())
	}
	if buf.DroppedTotal() != 1 {
		t.Fatalf("expected 1 dropped sample, got %d", buf.DroppedTotal())
	}
	drained := buf.Drain(10)
	if len(drained) != 3 || drained[0].Name != "m2" || drained[2].Name != "m4" {
		t.Fatalf("unexpected FIFO order: %+v", drained)
	}
}

func TestEncodePromWriteRequest(t *testing.T) {
	raw := encodePromWriteRequest([]model.MetricSample{
		{
			Name:      "hydra_agent_up",
			Labels:    map[string]string{"host": "node-1", "biz": "order"},
			Value:     1,
			Timestamp: 1733800000000,
		},
	})
	if len(raw) == 0 {
		t.Fatal("expected non-empty protobuf payload")
	}
}

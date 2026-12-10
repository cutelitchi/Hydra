package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
	"github.com/golang/snappy"
)

// RemoteWriter pushes Prometheus-compatible samples via standard remote_write (Protobuf + Snappy)
// and caches the latest snapshot for optional Pull (/metrics) mode.
type RemoteWriter struct {
	endpoint string
	client   *http.Client

	mu     sync.RWMutex
	latest []model.MetricSample
}

func NewRemoteWriter(endpoint string) *RemoteWriter {
	return &RemoteWriter{
		endpoint: endpoint,
		client:   &http.Client{Timeout: 8 * time.Second},
	}
}

func (w *RemoteWriter) UpdateLatest(samples []model.MetricSample) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.latest = append(w.latest[:0], samples...)
}

func (w *RemoteWriter) Write(ctx context.Context, samples []model.MetricSample) error {
	if w.endpoint == "" || len(samples) == 0 {
		return nil
	}
	payload := encodePromWriteRequest(samples)
	compressed := snappy.Encode(nil, payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.endpoint, bytes.NewReader(compressed))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "snappy")
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("X-Prometheus-Remote-Write-Version", "0.1.0")
	req.Header.Set("User-Agent", "hydra-agent")

	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("remote_write returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// ServeMetrics exposes the latest collected samples in Prometheus text exposition format (Pull mode).
func (w *RemoteWriter) ServeMetrics(rw http.ResponseWriter, _ *http.Request) {
	w.mu.RLock()
	snapshot := make([]model.MetricSample, len(w.latest))
	copy(snapshot, w.latest)
	w.mu.RUnlock()

	rw.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var sb strings.Builder
	for _, s := range snapshot {
		if math.IsNaN(s.Value) || math.IsInf(s.Value, 0) {
			continue
		}
		sb.WriteString(s.Name)
		if len(s.Labels) > 0 {
			keys := make([]string, 0, len(s.Labels))
			for k := range s.Labels {
				if k == "__name__" {
					continue
				}
				keys = append(keys, k)
			}
			sort.Strings(keys)
			sb.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					sb.WriteByte(',')
				}
				sb.WriteString(k)
				sb.WriteString(`="`)
				sb.WriteString(escapeLabelValue(s.Labels[k]))
				sb.WriteByte('"')
			}
			sb.WriteByte('}')
		}
		fmt.Fprintf(&sb, " %g %d\n", s.Value, s.Timestamp)
	}
	_, _ = rw.Write([]byte(sb.String()))
}

func escapeLabelValue(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

// --- Minimal Prometheus Remote Write Protobuf Wire Encoder ---
// message WriteRequest { repeated TimeSeries timeseries = 1; }
// message TimeSeries   { repeated Label labels = 1; repeated Sample samples = 2; }
// message Label        { string name = 1; string value = 2; }
// message Sample       { double value = 1; int64 timestamp = 2; }

func encodePromWriteRequest(samples []model.MetricSample) []byte {
	var out []byte
	var tsBuf []byte
	for _, s := range samples {
		if math.IsNaN(s.Value) || math.IsInf(s.Value, 0) {
			continue
		}
		tsBuf = tsBuf[:0]

		// Labels must be sorted lexicographically by name per Prometheus remote_write spec.
		pairs := make([][2]string, 0, len(s.Labels)+1)
		pairs = append(pairs, [2]string{"__name__", s.Name})
		for k, v := range s.Labels {
			if k == "__name__" || k == "" {
				continue
			}
			pairs = append(pairs, [2]string{k, v})
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i][0] < pairs[j][0] })

		for _, p := range pairs {
			var lbl []byte
			lbl = appendStringField(lbl, 1, p[0])
			lbl = appendStringField(lbl, 2, p[1])
			tsBuf = appendBytesField(tsBuf, 1, lbl)
		}

		var smp []byte
		// field 1: double value (wire type 1 = 64-bit)
		smp = append(smp, (1<<3)|1)
		var fb [8]byte
		binary.LittleEndian.PutUint64(fb[:], math.Float64bits(s.Value))
		smp = append(smp, fb[:]...)
		// field 2: int64 timestamp (wire type 0 = varint)
		smp = append(smp, (2<<3)|0)
		smp = binary.AppendUvarint(smp, uint64(s.Timestamp))

		tsBuf = appendBytesField(tsBuf, 2, smp)
		out = appendBytesField(out, 1, tsBuf)
	}
	return out
}

func appendStringField(dst []byte, fieldNum uint64, s string) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|2)
	dst = binary.AppendUvarint(dst, uint64(len(s)))
	return append(dst, s...)
}

func appendBytesField(dst []byte, fieldNum uint64, b []byte) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|2)
	dst = binary.AppendUvarint(dst, uint64(len(b)))
	return append(dst, b...)
}

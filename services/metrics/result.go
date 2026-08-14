package metrics

import (
	hdr "github.com/HdrHistogram/hdrhistogram-go"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// LatencyStats holds latency percentiles in nanoseconds (PRD §13, §39). Tail
// percentiles (p99/p99.9) matter more than the mean for trading workloads.
type LatencyStats struct {
	MinNs  int64 `json:"min_ns"`
	MeanNs int64 `json:"mean_ns"`
	P50Ns  int64 `json:"p50_ns"`
	P90Ns  int64 `json:"p90_ns"`
	P95Ns  int64 `json:"p95_ns"`
	P99Ns  int64 `json:"p99_ns"`
	P999Ns int64 `json:"p999_ns"`
	MaxNs  int64 `json:"max_ns"`
}

func latencyFromHist(h *hdr.Histogram) LatencyStats {
	return LatencyStats{
		MinNs:  h.Min(),
		MeanNs: int64(h.Mean()),
		P50Ns:  h.ValueAtQuantile(50),
		P90Ns:  h.ValueAtQuantile(90),
		P95Ns:  h.ValueAtQuantile(95),
		P99Ns:  h.ValueAtQuantile(99),
		P999Ns: h.ValueAtQuantile(99.9),
		MaxNs:  h.Max(),
	}
}

// StreamResult is the aggregated result for one (type, channel) stream.
type StreamResult struct {
	Type          string       `json:"type"`
	Channel       string       `json:"channel"`
	Sent          uint64       `json:"sent"`
	Received      uint64       `json:"received"` // distinct
	Missing       uint64       `json:"missing"`
	Duplicate     uint64       `json:"duplicate"`
	Reordered     uint64       `json:"reordered"`
	LossPercent   float64      `json:"loss_percent"`
	BytesReceived uint64       `json:"bytes_received"`
	MsgsPerSec    float64      `json:"msgs_per_sec"`
	BytesPerSec   float64      `json:"bytes_per_sec"`
	Latency       LatencyStats `json:"latency"`
}

// Result is the full processed result for one experiment run (PRD §20).
type Result struct {
	ExperimentID string         `json:"experiment_id"`
	Transport    string         `json:"transport"`
	Profile      string         `json:"profile"`
	ClockSync    string         `json:"clock_sync"` // "true_one_way" | "rtt_half"
	ClientKind   string         `json:"client_kind"`
	DurationSec  float64        `json:"duration_sec"`
	Streams      []StreamResult `json:"streams"`
	Overall      StreamResult   `json:"overall"`
	Meta         map[string]any `json:"meta,omitempty"`
}

// Finalize aggregates all observed samples into a Result. sent maps each stream
// key to how many messages the sender emitted, used to compute loss.
func (r *Recorder) Finalize(sent map[Key]uint64, durationNs int64) Result {
	r.mu.Lock()
	defer r.mu.Unlock()

	durSec := float64(durationNs) / 1e9
	res := Result{}
	overallHist := hdr.New(1, 60_000_000_000, 3)
	var totSent, totRecv, totMissing, totDup, totReord, totBytes uint64

	for k, st := range r.streams {
		distinct := st.seen.count()
		want := sent[k]
		var missing uint64
		if want > distinct {
			missing = want - distinct
		}
		loss := 0.0
		if want > 0 {
			loss = float64(missing) / float64(want) * 100
		}
		sr := StreamResult{
			Type:          k.Type.String(),
			Channel:       k.Channel.String(),
			Sent:          want,
			Received:      distinct,
			Missing:       missing,
			Duplicate:     st.duplicate,
			Reordered:     st.reordered,
			LossPercent:   loss,
			BytesReceived: st.bytes,
			Latency:       latencyFromHist(st.hist),
		}
		if durSec > 0 {
			sr.MsgsPerSec = float64(distinct) / durSec
			sr.BytesPerSec = float64(st.bytes) / durSec
		}
		res.Streams = append(res.Streams, sr)

		_ = overallHist.Merge(st.hist)
		totSent += want
		totRecv += distinct
		totMissing += missing
		totDup += st.duplicate
		totReord += st.reordered
		totBytes += st.bytes
	}

	res.Overall = StreamResult{
		Type:          "ALL",
		Channel:       "ALL",
		Sent:          totSent,
		Received:      totRecv,
		Missing:       totMissing,
		Duplicate:     totDup,
		Reordered:     totReord,
		BytesReceived: totBytes,
		Latency:       latencyFromHist(overallHist),
	}
	if totSent > 0 {
		res.Overall.LossPercent = float64(totMissing) / float64(totSent) * 100
	}
	if durSec > 0 {
		res.Overall.MsgsPerSec = float64(totRecv) / durSec
		res.Overall.BytesPerSec = float64(totBytes) / durSec
	}
	res.DurationSec = durSec
	return res
}

// KeyOf builds a metrics key from an envelope.
func KeyOf(env *pb.Envelope) Key {
	return Key{Type: env.GetMessageType(), Channel: env.GetChannel()}
}

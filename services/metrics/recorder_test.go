package metrics

import (
	"testing"

	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// TestPercentilesAndReliability feeds a known dataset and checks the derived
// percentiles and reliability counters (PRD §13).
func TestPercentilesAndReliability(t *testing.T) {
	r := NewRecorder()
	k := Key{Type: pb.MessageType_MESSAGE_TYPE_MARKET_DATA, Channel: pb.Channel_CHANNEL_STREAM}

	// seqs 0..99 arrive in order, latency = (seq+1)ms.
	for i := 0; i < 100; i++ {
		r.Observe(Sample{Seq: uint64(i), Type: k.Type, Channel: k.Channel, Bytes: 100, LatencyNs: int64(i+1) * 1_000_000})
	}
	r.Observe(Sample{Seq: 50, Type: k.Type, Channel: k.Channel, Bytes: 100, LatencyNs: 1_000_000})  // pure duplicate
	r.Observe(Sample{Seq: 150, Type: k.Type, Channel: k.Channel, Bytes: 100, LatencyNs: 1_000_000}) // fresh, advances max to 150
	r.Observe(Sample{Seq: 120, Type: k.Type, Channel: k.Channel, Bytes: 100, LatencyNs: 1_000_000}) // fresh, below max → reorder

	// distinct received = 102 (0..99,150,120). Sender emitted 107 → 5 missing.
	res := r.Finalize(map[Key]uint64{k: 107}, 1_000_000_000)
	if len(res.Streams) != 1 {
		t.Fatalf("want 1 stream, got %d", len(res.Streams))
	}
	s := res.Streams[0]
	if s.Received != 102 {
		t.Errorf("distinct received: want 102, got %d", s.Received)
	}
	if s.Missing != 5 {
		t.Errorf("missing: want 5, got %d", s.Missing)
	}
	if s.Duplicate != 1 {
		t.Errorf("duplicate: want 1, got %d", s.Duplicate)
	}
	if s.Reordered != 1 {
		t.Errorf("reordered: want 1, got %d", s.Reordered)
	}
	// p50 ~ 50ms, p99 ~ 99ms (within HDR 3-sig-fig tolerance).
	if ms := s.Latency.P50Ns / 1_000_000; ms < 49 || ms > 51 {
		t.Errorf("p50 ~50ms, got %dms", ms)
	}
	if ms := s.Latency.P99Ns / 1_000_000; ms < 98 || ms > 100 {
		t.Errorf("p99 ~99ms, got %dms", ms)
	}
	if s.LossPercent < 4.6 || s.LossPercent > 4.7 {
		t.Errorf("loss ~4.67%%, got %.2f", s.LossPercent)
	}
}

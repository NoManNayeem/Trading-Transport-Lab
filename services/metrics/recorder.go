// Package metrics computes transport-independent application metrics (PRD §13):
// latency percentiles (via HDR histograms for accurate p99.9), throughput, and
// reliability (missing/duplicate/reordered) derived from sequence numbers.
package metrics

import (
	"sync"

	hdr "github.com/HdrHistogram/hdrhistogram-go"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// Sample is one received message observation. LatencyNs is the one-way latency
// (receiver_monotonic - sender_monotonic on a shared clock; or RTT/2 for the
// browser path — the recorder is agnostic to how it was derived).
type Sample struct {
	Seq       uint64
	Type      pb.MessageType
	Channel   pb.Channel
	Bytes     int
	LatencyNs int64
}

// Key groups metrics by message type and channel (stream vs datagram).
type Key struct {
	Type    pb.MessageType
	Channel pb.Channel
}

// bitset is a growable set of seen sequence numbers for dup/loss detection.
type bitset struct{ w []uint64 }

func (b *bitset) setAndWasSet(i uint64) bool {
	word, bit := i/64, i%64
	for uint64(len(b.w)) <= word {
		b.w = append(b.w, 0)
	}
	mask := uint64(1) << bit
	was := b.w[word]&mask != 0
	b.w[word] |= mask
	return was
}

func (b *bitset) count() uint64 {
	var n uint64
	for _, x := range b.w {
		for x != 0 {
			x &= x - 1
			n++
		}
	}
	return n
}

type stream struct {
	hist      *hdr.Histogram
	seen      bitset
	received  uint64 // total observations incl. duplicates
	duplicate uint64
	reordered uint64
	maxSeq    int64
	bytes     uint64
	minSeq    uint64
	haveMin   bool
}

func newStream() *stream {
	// 1ns..60s range, 3 significant figures — accurate tails, bounded memory.
	return &stream{hist: hdr.New(1, 60_000_000_000, 3), maxSeq: -1}
}

// Recorder accumulates samples across all (type, channel) streams. Safe for
// concurrent Observe calls from multiple reader goroutines.
type Recorder struct {
	mu      sync.Mutex
	streams map[Key]*stream
}

// NewRecorder creates an empty recorder.
func NewRecorder() *Recorder {
	return &Recorder{streams: make(map[Key]*stream)}
}

// Observe records one received sample.
func (r *Recorder) Observe(s Sample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := Key{Type: s.Type, Channel: s.Channel}
	st := r.streams[k]
	if st == nil {
		st = newStream()
		r.streams[k] = st
	}
	st.received++
	st.bytes += uint64(s.Bytes)
	if s.LatencyNs > 0 {
		_ = st.hist.RecordValue(s.LatencyNs)
	}
	if st.seen.setAndWasSet(s.Seq) {
		// A repeated sequence is a duplicate; ordering is judged on first arrival only.
		st.duplicate++
	} else if int64(s.Seq) < st.maxSeq {
		// First arrival of a sequence below the current max → out of order.
		st.reordered++
	}
	if int64(s.Seq) > st.maxSeq {
		st.maxSeq = int64(s.Seq)
	}
	if !st.haveMin || s.Seq < st.minSeq {
		st.minSeq = s.Seq
		st.haveMin = true
	}
}

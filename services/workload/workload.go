// Package workload is the deterministic trading-workload generator (PRD §11-12).
// Given a profile and a random seed it yields the SAME sequence of messages
// every run, so experiments are repeatable. Each message class has its own
// PRNG stream, so payload content is independent of real-time interleaving and
// determinism does not depend on scheduler timing.
package workload

import (
	"container/heap"
	"math/rand/v2"
	"time"

	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// ClassConfig configures one message class.
type ClassConfig struct {
	RatePerSecond    int  `yaml:"rate_per_second"`
	MessageSizeBytes int  `yaml:"message_size_bytes"`
	Reliable         bool `yaml:"reliable"` // stream (true) vs datagram (false)
}

// Profile is a workload definition loaded from YAML.
type Profile struct {
	Name            string      `yaml:"name"`
	DurationSeconds int         `yaml:"duration_seconds"`
	RandomSeed      uint64      `yaml:"random_seed"`
	MarketData      ClassConfig `yaml:"market_data"`
	Orders          ClassConfig `yaml:"orders"`
	Executions      ClassConfig `yaml:"executions"`
	Risk            ClassConfig `yaml:"risk"`
}

// Msg is one planned message. Offset is the intended send time relative to
// workload start; the sender stamps the real monotonic clock at actual send.
type Msg struct {
	Seq      uint64
	Type     pb.MessageType
	Offset   time.Duration
	Size     int
	Reliable bool
	Payload  []byte
}

// class couples a message type with its config and derived PRNG seed.
type class struct {
	typ  pb.MessageType
	cfg  ClassConfig
	salt uint64
}

// classes returns the enabled classes in a fixed order (deterministic tie-break).
func (p Profile) classes() []class {
	all := []class{
		{pb.MessageType_MESSAGE_TYPE_MARKET_DATA, p.MarketData, 0x1},
		{pb.MessageType_MESSAGE_TYPE_NEW_ORDER, p.Orders, 0x2},
		{pb.MessageType_MESSAGE_TYPE_EXECUTION_REPORT, p.Executions, 0x3},
		{pb.MessageType_MESSAGE_TYPE_RISK_UPDATE, p.Risk, 0x4},
	}
	out := all[:0]
	for _, c := range all {
		if c.cfg.RatePerSecond > 0 {
			out = append(out, c)
		}
	}
	return out
}

// emitter yields evenly-spaced messages for one class from its own PRNG stream.
type emitter struct {
	typ      pb.MessageType
	interval time.Duration
	size     int
	reliable bool
	rng      *rand.Rand
	next     time.Duration // next scheduled offset
	order    int           // stable tie-break among classes
}

func (e *emitter) fill() []byte {
	b := make([]byte, e.size)
	for i := range b {
		b[i] = byte(e.rng.Uint32())
	}
	return b
}

// emitterHeap orders emitters by next offset, then class order (deterministic).
type emitterHeap []*emitter

func (h emitterHeap) Len() int { return len(h) }
func (h emitterHeap) Less(i, j int) bool {
	if h[i].next != h[j].next {
		return h[i].next < h[j].next
	}
	return h[i].order < h[j].order
}
func (h emitterHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *emitterHeap) Push(x any)   { *h = append(*h, x.(*emitter)) }
func (h *emitterHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

// Generator streams the deterministic plan in time order without materializing
// the whole plan (safe for high-rate profiles).
type Generator struct {
	h        emitterHeap
	duration time.Duration
	seq      uint64
}

// NewGenerator builds a deterministic generator for the profile.
func NewGenerator(p Profile) *Generator {
	g := &Generator{duration: time.Duration(p.DurationSeconds) * time.Second}
	for i, c := range p.classes() {
		// Independent, seed-derived PRNG per class → interleaving-independent payloads.
		rng := rand.New(rand.NewPCG(p.RandomSeed, p.RandomSeed^(c.salt*0x9E3779B97F4A7C15)))
		interval := time.Second / time.Duration(c.cfg.RatePerSecond)
		e := &emitter{
			typ:      c.typ,
			interval: interval,
			size:     c.cfg.MessageSizeBytes,
			reliable: c.cfg.Reliable,
			rng:      rng,
			next:     interval, // first message one interval in
			order:    i,
		}
		g.h = append(g.h, e)
	}
	heap.Init(&g.h)
	return g
}

// Next returns the next message in time order, or ok=false when the plan is done.
func (g *Generator) Next() (Msg, bool) {
	if g.h.Len() == 0 {
		return Msg{}, false
	}
	e := g.h[0]
	if e.next > g.duration {
		return Msg{}, false
	}
	m := Msg{
		Seq:      g.seq,
		Type:     e.typ,
		Offset:   e.next,
		Size:     e.size,
		Reliable: e.reliable,
		Payload:  e.fill(),
	}
	g.seq++
	e.next += e.interval
	heap.Fix(&g.h, 0)
	return m, true
}

// Take returns up to n messages (helper for tests and previews).
func (g *Generator) Take(n int) []Msg {
	out := make([]Msg, 0, n)
	for i := 0; i < n; i++ {
		m, ok := g.Next()
		if !ok {
			break
		}
		out = append(out, m)
	}
	return out
}

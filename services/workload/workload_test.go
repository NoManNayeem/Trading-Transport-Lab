package workload

import (
	"bytes"
	"testing"
)

func testProfile() Profile {
	return Profile{
		Name:            "t",
		DurationSeconds: 1,
		RandomSeed:      42,
		MarketData:      ClassConfig{RatePerSecond: 1000, MessageSizeBytes: 64, Reliable: false},
		Orders:          ClassConfig{RatePerSecond: 100, MessageSizeBytes: 32, Reliable: true},
		Risk:            ClassConfig{RatePerSecond: 10, MessageSizeBytes: 16, Reliable: true},
	}
}

// TestDeterminism verifies that the same seed produces a byte-identical message
// stream — the core repeatability guarantee (PRD §12).
func TestDeterminism(t *testing.T) {
	a := NewGenerator(testProfile()).Take(500)
	b := NewGenerator(testProfile()).Take(500)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("length mismatch or empty: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Seq != b[i].Seq || a[i].Type != b[i].Type ||
			a[i].Offset != b[i].Offset || a[i].Reliable != b[i].Reliable ||
			!bytes.Equal(a[i].Payload, b[i].Payload) {
			t.Fatalf("message %d differs between runs", i)
		}
	}
}

// TestDifferentSeedDiffers guards against a broken seed derivation.
func TestDifferentSeedDiffers(t *testing.T) {
	p := testProfile()
	a := NewGenerator(p).Take(200)
	p.RandomSeed = 99
	b := NewGenerator(p).Take(200)
	same := true
	for i := range a {
		if !bytes.Equal(a[i].Payload, b[i].Payload) {
			same = false
			break
		}
	}
	if same {
		t.Fatal("different seeds produced identical payloads")
	}
}

// TestTimeOrdered verifies the generator yields messages in non-decreasing offset.
func TestTimeOrdered(t *testing.T) {
	msgs := NewGenerator(testProfile()).Take(1000)
	for i := 1; i < len(msgs); i++ {
		if msgs[i].Offset < msgs[i-1].Offset {
			t.Fatalf("out of order at %d: %v < %v", i, msgs[i].Offset, msgs[i-1].Offset)
		}
	}
}

// TestSequenceContiguous verifies sequence numbers are 0..n-1 with no gaps.
func TestSequenceContiguous(t *testing.T) {
	msgs := NewGenerator(testProfile()).Take(300)
	for i, m := range msgs {
		if m.Seq != uint64(i) {
			t.Fatalf("seq gap at %d: got %d", i, m.Seq)
		}
	}
}

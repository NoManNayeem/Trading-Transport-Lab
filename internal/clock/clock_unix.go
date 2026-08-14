//go:build unix

// Package clock provides a process-independent monotonic clock.
//
// On the same host, CLOCK_MONOTONIC is system-wide: two separate processes
// (e.g. the gateway and the headless load client) read the same timeline. That
// is what lets us compute *true* one-way latency by putting the sender's
// reading in the envelope and subtracting it from the receiver's reading — no
// cross-process epoch mismatch (PRD §14). Go's time.Now() monotonic reading is
// unsuitable because it is relative to process start and is stripped when
// serialized.
package clock

import "golang.org/x/sys/unix"

// MonotonicNs returns nanoseconds from the system monotonic clock. Values are
// comparable across processes on the same host but carry no wall-clock meaning.
func MonotonicNs() int64 {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return 0
	}
	return ts.Nano()
}

// Package runner contains the server-side workload driver and the client-side
// measurement loop, shared so the gateway and load client agree exactly on the
// protocol (PRD §7, §32).
package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/tradingtransportlab/ttl/internal/clock"
	"github.com/tradingtransportlab/ttl/internal/control"
	"github.com/tradingtransportlab/ttl/internal/gwtransport"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
	"github.com/tradingtransportlab/ttl/services/workload"
)

func streamKey(t pb.MessageType, reliable bool) string {
	ch := pb.Channel_CHANNEL_DATAGRAM
	if reliable {
		ch = pb.Channel_CHANNEL_STREAM
	}
	return fmt.Sprintf("%s|%s", t.String(), ch.String())
}

// ServeSession is the gateway session handler: it waits for a START control
// message, generates the requested profile deterministically, and pushes every
// message to the client stamped with the shared monotonic clock at send time.
// When the plan is exhausted it sends a DONE control message with per-stream
// sent counts.
func ServeSession(ctx context.Context, s gwtransport.Session, profilesDir string) error {
	// 1. Wait for START. While waiting, answer PING with PONG so browser clients
	//    can measure RTT/2 (their clock is independent of the server's — PRD §14).
	var start control.StartMsg
	for {
		env, err := s.Recv()
		if err != nil {
			return err
		}
		switch env.GetMessageType() {
		case pb.MessageType_MESSAGE_TYPE_PING:
			t := clock.MonotonicNs()
			pong := pb.Envelope_builder{
				ConnectionId:       s.ConnectionID(),
				SequenceNumber:     env.GetSequenceNumber(),
				TSendNs:            t,
				MessageType:        pb.MessageType_MESSAGE_TYPE_PONG,
				ServerProcessingNs: clock.MonotonicNs() - t,
			}.Build()
			if err := s.SendStream(pong); err != nil {
				return err
			}
		case pb.MessageType_MESSAGE_TYPE_CONTROL:
			if m, err := control.DecodeStart(env.GetPayload()); err == nil && m.Profile != "" {
				start = m
			}
		}
		if start.Profile != "" {
			break
		}
	}

	profile, err := workload.LoadProfile(filepath.Join(profilesDir, start.Profile+".yaml"))
	if err != nil {
		return err
	}

	// 2. Generate and pace the deterministic plan (server → client).
	gen := workload.NewGenerator(profile)
	sent := make(map[string]uint64)
	var total uint64
	t0 := clock.MonotonicNs()

	msg, ok := gen.Next()
	for ok {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		elapsed := time.Duration(clock.MonotonicNs() - t0)
		for ok && msg.Offset <= elapsed {
			env := pb.Envelope_builder{
				ExperimentId:   start.ExperimentID,
				ConnectionId:   s.ConnectionID(),
				SequenceNumber: msg.Seq,
				TSendNs:        clock.MonotonicNs(),
				MessageType:    msg.Type,
				PayloadSize:    uint32(len(msg.Payload)),
				Payload:        msg.Payload,
			}.Build()
			var serr error
			if msg.Reliable {
				serr = s.SendStream(env)
			} else {
				serr = s.SendDatagram(env)
			}
			if serr != nil {
				return serr
			}
			sent[streamKey(msg.Type, msg.Reliable)]++
			total++
			msg, ok = gen.Next()
		}
		if ok {
			if sleep := msg.Offset - elapsed; sleep > 0 {
				if sleep > time.Millisecond {
					sleep = time.Millisecond
				}
				time.Sleep(sleep)
			}
		}
	}

	// 3. Signal completion with sent totals.
	done := control.DoneMsg{TotalSent: total, Sent: sent}
	doneEnv := pb.Envelope_builder{
		ExperimentId: start.ExperimentID,
		ConnectionId: s.ConnectionID(),
		TSendNs:      clock.MonotonicNs(),
		MessageType:  pb.MessageType_MESSAGE_TYPE_CONTROL,
		Payload:      done.Encode(),
	}.Build()
	return s.SendStream(doneEnv)
}

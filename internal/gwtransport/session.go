// Package gwtransport implements the server side of the three benchmark
// transports (WebSocket, WebRTC DataChannel, WebTransport/HTTP-3) behind one
// uniform Session abstraction so the workload/echo logic is identical for all
// three (PRD §7, §32).
package gwtransport

import (
	"context"
	"sync/atomic"

	"github.com/tradingtransportlab/ttl/internal/clock"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// Transport kind identifiers, recorded in every experiment (PRD §10, §34).
const (
	KindWebSocket    = "websocket"
	KindWebRTC       = "webrtc"
	KindWebTransport = "webtransport"
)

// Session is one client connection over any transport. Sends distinguish the
// reliable/ordered path (SendStream) from the loss-tolerant path
// (SendDatagram). Transports without an unreliable path fall back to the
// reliable one and report CHANNEL_STREAM on the envelope.
type Session interface {
	SendStream(env *pb.Envelope) error
	SendDatagram(env *pb.Envelope) error
	Recv() (*pb.Envelope, error)
	Close() error
	Transport() string
	RemoteAddr() string
	ConnectionID() uint64
}

var connCounter atomic.Uint64

// nextConnID hands out a process-unique connection id.
func nextConnID() uint64 { return connCounter.Add(1) }

// EchoHandler is the Phase-1 session handler: it replies to PING with PONG
// (stamping server_processing_ns so a browser can estimate one-way latency),
// and drains other inbound messages. Later phases replace this with the
// workload/metrics handler.
func EchoHandler(ctx context.Context, s Session, onRecv func(*pb.Envelope)) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		env, err := s.Recv()
		if err != nil {
			return err
		}
		if onRecv != nil {
			onRecv(env)
		}
		if env.GetMessageType() == pb.MessageType_MESSAGE_TYPE_PING {
			start := clock.MonotonicNs()
			reply := pb.Envelope_builder{
				ExperimentId:       env.GetExperimentId(),
				ConnectionId:       s.ConnectionID(),
				SequenceNumber:     env.GetSequenceNumber(),
				TSendNs:            clock.MonotonicNs(),
				MessageType:        pb.MessageType_MESSAGE_TYPE_PONG,
				Channel:            pb.Channel_CHANNEL_STREAM,
				ServerProcessingNs: clock.MonotonicNs() - start,
			}.Build()
			if err := s.SendStream(reply); err != nil {
				return err
			}
		}
	}
}

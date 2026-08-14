package clienttransport

import (
	"context"
	"fmt"

	"github.com/tradingtransportlab/ttl/internal/gwtransport"
)

// Transports lists the supported transport identifiers.
func Transports() []string {
	return []string{gwtransport.KindWebSocket, gwtransport.KindWebRTC, gwtransport.KindWebTransport}
}

// Dial connects to the gateway over the named transport. httpHost serves the
// WebSocket (:8080) and WebRTC signaling endpoints; wtHost serves WebTransport
// (:8443). Both default to the same host in single-machine benchmarks.
func Dial(ctx context.Context, transport, host string) (Conn, error) {
	switch transport {
	case gwtransport.KindWebSocket:
		return DialWebSocket(ctx, fmt.Sprintf("ws://%s:8080/ws", host))
	case gwtransport.KindWebRTC:
		return DialWebRTC(ctx, fmt.Sprintf("ws://%s:8080/webrtc-signal", host))
	case gwtransport.KindWebTransport:
		return DialWebTransport(ctx, fmt.Sprintf("https://%s:8443/webtransport", host))
	default:
		return nil, fmt.Errorf("unknown transport %q (want one of %v)", transport, Transports())
	}
}

package gwtransport

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/coder/websocket"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// wsSession adapts a coder/websocket connection to the Session interface. A
// WebSocket is a single reliable ordered channel over TCP, so SendDatagram
// falls back to SendStream (there is no unreliable path — PRD §9.1).
type wsSession struct {
	ctx    context.Context
	conn   *websocket.Conn
	connID uint64
	remote string
}

func (s *wsSession) Transport() string                 { return KindWebSocket }
func (s *wsSession) RemoteAddr() string                { return s.remote }
func (s *wsSession) ConnectionID() uint64              { return s.connID }
func (s *wsSession) Close() error                      { return s.conn.Close(websocket.StatusNormalClosure, "") }
func (s *wsSession) SendDatagram(e *pb.Envelope) error { return s.SendStream(e) }

func (s *wsSession) SendStream(env *pb.Envelope) error {
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return s.conn.Write(s.ctx, websocket.MessageBinary, b)
}

func (s *wsSession) Recv() (*pb.Envelope, error) {
	typ, b, err := s.conn.Read(s.ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, fmt.Errorf("websocket: expected binary frame, got %v", typ)
	}
	return wire.Unmarshal(b)
}

// WebSocketHandler returns an http.Handler that upgrades to WebSocket and runs
// the provided session handler. binaryType must be "arraybuffer" on the client.
func WebSocketHandler(run func(context.Context, Session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			// Dev only: the browser client is served from a different origin.
			InsecureSkipVerify: true,
		})
		if err != nil {
			return
		}
		// No read limit: high-rate benchmark traffic and large market-data payloads.
		conn.SetReadLimit(-1)
		remote := r.RemoteAddr
		if host, _, e := net.SplitHostPort(remote); e == nil {
			remote = host
		}
		sess := &wsSession{ctx: r.Context(), conn: conn, connID: nextConnID(), remote: remote}
		defer sess.Close()
		run(r.Context(), sess)
	})
}

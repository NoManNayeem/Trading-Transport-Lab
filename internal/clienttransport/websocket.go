package clienttransport

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
	"github.com/tradingtransportlab/ttl/internal/gwtransport"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

type wsConn struct {
	ctx  context.Context
	conn *websocket.Conn
}

// DialWebSocket connects to the gateway's /ws endpoint.
func DialWebSocket(ctx context.Context, url string) (Conn, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(-1)
	return &wsConn{ctx: ctx, conn: conn}, nil
}

func (c *wsConn) Kind() string { return gwtransport.KindWebSocket }
func (c *wsConn) Close() error { return c.conn.Close(websocket.StatusNormalClosure, "") }

func (c *wsConn) SendStream(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_STREAM)
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return c.conn.Write(c.ctx, websocket.MessageBinary, b)
}

// SendDatagram falls back to the reliable channel: WebSocket has no unreliable path.
func (c *wsConn) SendDatagram(env *pb.Envelope) error { return c.SendStream(env) }

func (c *wsConn) Recv() (*pb.Envelope, error) {
	typ, b, err := c.conn.Read(c.ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, fmt.Errorf("websocket: expected binary, got %v", typ)
	}
	return wire.Unmarshal(b)
}

package clienttransport

import (
	"context"
	"crypto/tls"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/webtransport-go"
	"github.com/tradingtransportlab/ttl/internal/gwtransport"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

type wtConn struct {
	ctx    context.Context
	sess   *webtransport.Session
	stream *webtransport.Stream
	inbox  chan *pb.Envelope
	errc   chan error
}

// DialWebTransport connects to the gateway over HTTP-3/QUIC, opening one
// bidirectional stream for reliable traffic (datagrams for loss-tolerant).
// InsecureSkipVerify is used because dev uses a self-signed ECDSA cert.
func DialWebTransport(ctx context.Context, url string) (Conn, error) {
	tr := &webtransport.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // dev self-signed cert
			NextProtos:         []string{"h3"},
		},
		QUICConfig: &quic.Config{
			EnableDatagrams:                  true,
			EnableStreamResetPartialDelivery: true,
		},
	}
	_, sess, err := tr.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	stream, err := sess.OpenStreamSync(ctx)
	if err != nil {
		sess.CloseWithError(1, "open stream")
		return nil, err
	}
	c := &wtConn{
		ctx:    ctx,
		sess:   sess,
		stream: stream,
		inbox:  make(chan *pb.Envelope, 4096),
		errc:   make(chan error, 1),
	}
	go c.readStream()
	go c.readDatagrams()
	return c, nil
}

func (c *wtConn) Kind() string { return gwtransport.KindWebTransport }
func (c *wtConn) Close() error { return c.sess.CloseWithError(0, "") }

func (c *wtConn) SendStream(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_STREAM)
	return wire.WriteFrame(c.stream, env)
}

func (c *wtConn) SendDatagram(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return c.sess.SendDatagram(b)
}

func (c *wtConn) Recv() (*pb.Envelope, error) {
	// Prefer buffered messages over a pending error: on graceful shutdown the
	// server sends DONE and then FINs the stream, so the DONE frame is already
	// in inbox when EOF lands in errc — draining inbox first avoids losing it to
	// a select race.
	select {
	case env := <-c.inbox:
		return env, nil
	default:
	}
	select {
	case env := <-c.inbox:
		return env, nil
	case err := <-c.errc:
		return nil, err
	}
}

func (c *wtConn) readStream() {
	for {
		env, err := wire.ReadFrame(c.stream)
		if err != nil {
			c.errc <- err
			return
		}
		env.SetChannel(pb.Channel_CHANNEL_STREAM)
		c.inbox <- env
	}
}

func (c *wtConn) readDatagrams() {
	for {
		b, err := c.sess.ReceiveDatagram(c.ctx)
		if err != nil {
			return
		}
		env, err := wire.Unmarshal(b)
		if err != nil {
			continue
		}
		env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
		select {
		case c.inbox <- env:
		default:
		}
	}
}

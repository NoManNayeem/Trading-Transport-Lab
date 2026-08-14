package gwtransport

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// wtSession maps WebTransport onto Session: reliable/ordered traffic rides one
// bidirectional QUIC stream (length-framed), loss-tolerant traffic rides QUIC
// datagrams (PRD §9.3). Inbound stream frames and datagrams are merged into one
// channel so Recv is uniform with the other transports.
type wtSession struct {
	sess   *webtransport.Session
	stream *webtransport.Stream
	connID uint64
	inbox  chan *pb.Envelope
	errc   chan error
}

func (s *wtSession) Transport() string    { return KindWebTransport }
func (s *wtSession) RemoteAddr() string   { return s.sess.RemoteAddr().String() }
func (s *wtSession) ConnectionID() uint64 { return s.connID }
func (s *wtSession) Close() error         { return s.sess.CloseWithError(0, "") }

func (s *wtSession) SendStream(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_STREAM)
	return wire.WriteFrame(s.stream, env)
}

func (s *wtSession) SendDatagram(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return s.sess.SendDatagram(b)
}

func (s *wtSession) Recv() (*pb.Envelope, error) {
	select {
	case env := <-s.inbox:
		return env, nil
	case err := <-s.errc:
		return nil, err
	}
}

// readStream pumps length-framed envelopes from the reliable bidi stream.
func (s *wtSession) readStream() {
	for {
		env, err := wire.ReadFrame(s.stream)
		if err != nil {
			s.errc <- err
			return
		}
		env.SetChannel(pb.Channel_CHANNEL_STREAM)
		s.inbox <- env
	}
}

// readDatagrams pumps loss-tolerant datagrams.
func (s *wtSession) readDatagrams(ctx context.Context) {
	for {
		b, err := s.sess.ReceiveDatagram(ctx)
		if err != nil {
			return // datagram errors are non-fatal; stream errors terminate the session
		}
		env, err := wire.Unmarshal(b)
		if err != nil {
			continue
		}
		env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
		select {
		case s.inbox <- env:
		case <-ctx.Done():
			return
		}
	}
}

// WebTransportServer serves WebTransport/HTTP-3 over QUIC on addr using the
// given TLS certificate. The client must open exactly one bidirectional stream
// for reliable traffic after connecting.
type WebTransportServer struct {
	Addr     string
	CertFile string
	KeyFile  string
	Path     string
	Run      func(context.Context, Session)
}

func (ws *WebTransportServer) ListenAndServe() error {
	cert, err := tls.LoadX509KeyPair(ws.CertFile, ws.KeyFile)
	if err != nil {
		return err
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{http3.NextProtoH3},
		MinVersion:   tls.VersionTLS13,
	}
	wt := &webtransport.Server{
		H3: &http3.Server{
			Addr:            ws.Addr,
			TLSConfig:       tlsConf,
			EnableDatagrams: true,
		},
		CheckOrigin: func(r *http.Request) bool { return true }, // dev only
	}
	mux := http.NewServeMux()
	mux.HandleFunc(ws.Path, func(w http.ResponseWriter, r *http.Request) {
		sess, err := wt.Upgrade(w, r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		stream, err := sess.AcceptStream(ctx)
		if err != nil {
			sess.CloseWithError(1, "no stream")
			return
		}
		s := &wtSession{
			sess:   sess,
			stream: stream,
			connID: nextConnID(),
			inbox:  make(chan *pb.Envelope, 1024),
			errc:   make(chan error, 1),
		}
		go s.readStream()
		go s.readDatagrams(ctx)
		ws.Run(ctx, s)
		// Graceful shutdown: close the send side of the reliable stream so the
		// final DONE frame is flushed with a FIN (an abrupt session
		// CloseWithError would discard buffered stream data and the client would
		// see a SessionError instead of DONE). Then wait briefly for the client
		// to close the session before tearing it down.
		_ = s.stream.Close()
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
		s.Close()
	})
	wt.H3.Handler = mux
	if err := wt.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

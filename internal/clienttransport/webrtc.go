package clienttransport

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/tradingtransportlab/ttl/internal/gwtransport"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

type signalMsg struct {
	Type      string                   `json:"type"`
	SDP       string                   `json:"sdp,omitempty"`
	Candidate *webrtc.ICECandidateInit `json:"candidate,omitempty"`
}

type wrtcConn struct {
	pc     *webrtc.PeerConnection
	orders *webrtc.DataChannel
	market *webrtc.DataChannel
	inbox  chan *pb.Envelope
	errc   chan error
}

// DialWebRTC establishes a WebRTC peer connection with the gateway, creating an
// ordered+reliable "orders" channel and an unordered maxRetransmits=0
// "market-data" channel, matching the browser client (PRD §9.2).
func DialWebRTC(ctx context.Context, signalURL string) (Conn, error) {
	wsConn, _, err := websocket.Dial(ctx, signalURL, nil)
	if err != nil {
		return nil, err
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		wsConn.Close(websocket.StatusInternalError, "")
		return nil, err
	}
	c := &wrtcConn{
		pc:    pc,
		inbox: make(chan *pb.Envelope, 4096),
		errc:  make(chan error, 1),
	}

	unordered := false
	var zero uint16 = 0
	c.orders, err = pc.CreateDataChannel(gwtransportDCOrders, nil)
	if err != nil {
		return nil, err
	}
	c.market, err = pc.CreateDataChannel(gwtransportDCMarket, &webrtc.DataChannelInit{
		Ordered:        &unordered,
		MaxRetransmits: &zero,
	})
	if err != nil {
		return nil, err
	}

	var opened sync.WaitGroup
	opened.Add(2)
	var onceOrders, onceMarket sync.Once
	c.orders.OnOpen(func() { onceOrders.Do(opened.Done) })
	c.market.OnOpen(func() { onceMarket.Do(opened.Done) })
	c.orders.OnMessage(c.recvFn(pb.Channel_CHANNEL_STREAM))
	c.market.OnMessage(c.recvFn(pb.Channel_CHANNEL_DATAGRAM))

	pc.OnICECandidate(func(cand *webrtc.ICECandidate) {
		if cand == nil {
			return
		}
		init := cand.ToJSON()
		b, _ := json.Marshal(signalMsg{Type: "candidate", Candidate: &init})
		_ = wsConn.Write(ctx, websocket.MessageText, b)
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(signalMsg{Type: "offer", SDP: offer.SDP})
	if err := wsConn.Write(ctx, websocket.MessageText, b); err != nil {
		return nil, err
	}

	// Signaling reader runs until the connection is up.
	go func() {
		for {
			_, data, err := wsConn.Read(ctx)
			if err != nil {
				return
			}
			var m signalMsg
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			switch m.Type {
			case "answer":
				_ = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.SDP})
			case "candidate":
				if m.Candidate != nil {
					_ = pc.AddICECandidate(*m.Candidate)
				}
			}
		}
	}()

	// Wait for both channels to open (bounded).
	done := make(chan struct{})
	go func() { opened.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		pc.Close()
		return nil, errors.New("webrtc: timed out opening data channels")
	case <-ctx.Done():
		pc.Close()
		return nil, ctx.Err()
	}
	return c, nil
}

const (
	gwtransportDCOrders = "orders"
	gwtransportDCMarket = "market-data"
)

func (c *wrtcConn) recvFn(ch pb.Channel) func(webrtc.DataChannelMessage) {
	return func(msg webrtc.DataChannelMessage) {
		env, err := wire.Unmarshal(msg.Data)
		if err != nil {
			return
		}
		env.SetChannel(ch)
		select {
		case c.inbox <- env:
		default:
		}
	}
}

func (c *wrtcConn) Kind() string { return gwtransport.KindWebRTC }
func (c *wrtcConn) Close() error { return c.pc.Close() }

func (c *wrtcConn) SendStream(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_STREAM)
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return c.orders.Send(b)
}

func (c *wrtcConn) SendDatagram(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return c.market.Send(b)
}

func (c *wrtcConn) Recv() (*pb.Envelope, error) {
	// Prefer buffered messages over a pending error (see wtConn.Recv).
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

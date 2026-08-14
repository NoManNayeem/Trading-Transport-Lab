package gwtransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/coder/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	"github.com/tradingtransportlab/ttl/internal/wire"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

var (
	webrtcAPIOnce sync.Once
	webrtcAPIInst *webrtc.API
	webrtcAPIErr  error
)

// webrtcAPI builds a single shared Pion API whose ICE uses a FIXED UDP port
// (via a UDP mux) and advertises a host-reachable IP (NAT1To1). This is what
// makes browser↔gateway WebRTC work behind Docker: the browser reaches the
// signaling WebSocket on :8080, but the actual ICE/SCTP data path needs a UDP
// port that is published to the host — ephemeral ports are not, so without this
// the DataChannels never open. mDNS QueryOnly additionally lets us resolve the
// browser's ".local" candidates. Env: TTL_WEBRTC_UDP_PORT (default 8444),
// TTL_WEBRTC_IP (advertised host candidate IP, default 127.0.0.1).
func webrtcAPI() (*webrtc.API, error) {
	webrtcAPIOnce.Do(func() {
		se := webrtc.SettingEngine{}
		se.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryOnly)

		port := 8444
		if v := os.Getenv("TTL_WEBRTC_UDP_PORT"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				port = n
			}
		}
		conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: port})
		if err != nil {
			webrtcAPIErr = fmt.Errorf("webrtc ICE UDP mux on :%d: %w", port, err)
			return
		}
		se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, conn))

		ip := os.Getenv("TTL_WEBRTC_IP")
		if ip == "" {
			ip = "127.0.0.1"
		}
		se.SetNAT1To1IPs([]string{ip}, webrtc.ICECandidateTypeHost)

		webrtcAPIInst = webrtc.NewAPI(webrtc.WithSettingEngine(se))
	})
	return webrtcAPIInst, webrtcAPIErr
}

// Data channel labels. The browser (offerer) creates both. "orders" is
// ordered+reliable (TCP-like); "market-data" is unordered with maxRetransmits=0
// (UDP-like), mapping to the reliable/loss-tolerant split (PRD §9.2).
const (
	dcOrders     = "orders"
	dcMarketData = "market-data"
)

// signalMsg is the JSON envelope exchanged on the signaling WebSocket. Signaling
// is out-of-band and NOT part of the benchmarked data transport (PRD §9.2).
type signalMsg struct {
	Type      string                   `json:"type"` // "offer" | "answer" | "candidate"
	SDP       string                   `json:"sdp,omitempty"`
	Candidate *webrtc.ICECandidateInit `json:"candidate,omitempty"`
}

type wrtcSession struct {
	pc       *webrtc.PeerConnection
	connID   uint64
	inbox    chan *pb.Envelope
	errc     chan error
	mu       sync.RWMutex
	orders   *webrtc.DataChannel
	market   *webrtc.DataChannel
	closeErr error
}

func (s *wrtcSession) Transport() string    { return KindWebRTC }
func (s *wrtcSession) RemoteAddr() string   { return "webrtc-peer" }
func (s *wrtcSession) ConnectionID() uint64 { return s.connID }
func (s *wrtcSession) Close() error         { return s.pc.Close() }

func (s *wrtcSession) SendStream(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_STREAM)
	s.mu.RLock()
	dc := s.orders
	s.mu.RUnlock()
	if dc == nil {
		return errors.New("webrtc: orders channel not open")
	}
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return dc.Send(b)
}

func (s *wrtcSession) SendDatagram(env *pb.Envelope) error {
	env.SetChannel(pb.Channel_CHANNEL_DATAGRAM)
	s.mu.RLock()
	dc := s.market
	s.mu.RUnlock()
	if dc == nil {
		// Fall back to reliable if the loss-tolerant channel is unavailable.
		return s.SendStream(env)
	}
	b, err := wire.Marshal(env)
	if err != nil {
		return err
	}
	return dc.Send(b)
}

func (s *wrtcSession) Recv() (*pb.Envelope, error) {
	select {
	case env := <-s.inbox:
		return env, nil
	case err := <-s.errc:
		return nil, err
	}
}

func (s *wrtcSession) attach(dc *webrtc.DataChannel, ch pb.Channel) {
	s.mu.Lock()
	if dc.Label() == dcMarketData {
		s.market = dc
	} else {
		s.orders = dc
	}
	s.mu.Unlock()
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		env, err := wire.Unmarshal(msg.Data)
		if err != nil {
			return
		}
		env.SetChannel(ch)
		select {
		case s.inbox <- env:
		default: // drop on overflow rather than block the SCTP reader
		}
	})
}

// WebRTCSignalingHandler returns an http.Handler that performs SDP-over-WebSocket
// signaling and then runs the Session handler once the peer connection is up.
func WebRTCSignalingHandler(run func(context.Context, Session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer wsConn.Close(websocket.StatusNormalClosure, "")
		ctx := r.Context()

		api, err := webrtcAPI()
		if err != nil {
			return
		}
		pc, err := api.NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			return
		}
		sess := &wrtcSession{
			pc:     pc,
			connID: nextConnID(),
			inbox:  make(chan *pb.Envelope, 4096),
			errc:   make(chan error, 1),
		}
		defer pc.Close()

		var runOnce sync.Once
		startRun := func() {
			go func() {
				run(ctx, sess)
				sess.errc <- errors.New("webrtc: session handler returned")
			}()
		}

		pc.OnDataChannel(func(dc *webrtc.DataChannel) {
			ch := pb.Channel_CHANNEL_STREAM
			if dc.Label() == dcMarketData {
				ch = pb.Channel_CHANNEL_DATAGRAM
			}
			sess.attach(dc, ch)
			dc.OnOpen(func() { runOnce.Do(startRun) })
		})

		// Trickle any locally-gathered ICE candidates to the browser.
		pc.OnICECandidate(func(c *webrtc.ICECandidate) {
			if c == nil {
				return
			}
			init := c.ToJSON()
			b, _ := json.Marshal(signalMsg{Type: "candidate", Candidate: &init})
			_ = wsConn.Write(ctx, websocket.MessageText, b)
		})

		// Signaling loop: expect an offer, produce an answer, accept candidates.
		for {
			_, data, err := wsConn.Read(ctx)
			if err != nil {
				return
			}
			var m signalMsg
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			switch m.Type {
			case "offer":
				if err := pc.SetRemoteDescription(webrtc.SessionDescription{
					Type: webrtc.SDPTypeOffer, SDP: m.SDP,
				}); err != nil {
					return
				}
				answer, err := pc.CreateAnswer(nil)
				if err != nil {
					return
				}
				if err := pc.SetLocalDescription(answer); err != nil {
					return
				}
				b, _ := json.Marshal(signalMsg{Type: "answer", SDP: answer.SDP})
				if err := wsConn.Write(ctx, websocket.MessageText, b); err != nil {
					return
				}
			case "candidate":
				if m.Candidate != nil {
					_ = pc.AddICECandidate(*m.Candidate)
				}
			default:
				_ = fmt.Sprintf("ignore %s", m.Type)
			}
		}
	})
}

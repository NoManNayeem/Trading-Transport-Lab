// Command gateway is the data-plane server. It exposes all three benchmark
// transports (WebSocket, WebRTC signaling+DataChannels, WebTransport/HTTP-3) on
// the SAME application protocol. Control-plane traffic is handled separately
// (PRD §27). Phase 1 runs the echo/skeleton handler.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tradingtransportlab/ttl/internal/gwtransport"
	"github.com/tradingtransportlab/ttl/internal/runner"
)

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	var (
		httpAddr    = getenv("TTL_HTTP_ADDR", ":8080") // WebSocket + WebRTC signaling
		wtAddr      = getenv("TTL_WT_ADDR", ":8443")   // WebTransport / HTTP-3 (UDP)
		certFile    = getenv("TTL_CERT", "infra/certs/localhost.pem")
		keyFile     = getenv("TTL_KEY", "infra/certs/localhost-key.pem")
		profilesDir = getenv("TTL_PROFILES", "experiments")
	)

	// Workload handler: on START, generate the requested profile server→client
	// and push it over the transport under test (PRD §4, §11).
	handler := func(ctx context.Context, s gwtransport.Session) {
		log.Printf("session open: transport=%s conn=%d remote=%s",
			s.Transport(), s.ConnectionID(), s.RemoteAddr())
		err := runner.ServeSession(ctx, s, profilesDir)
		log.Printf("session close: transport=%s conn=%d err=%v",
			s.Transport(), s.ConnectionID(), err)
	}

	// HTTP server: WebSocket + WebRTC signaling.
	mux := http.NewServeMux()
	mux.Handle("/ws", gwtransport.WebSocketHandler(handler))
	mux.Handle("/webrtc-signal", gwtransport.WebRTCSignalingHandler(handler))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	// Serve the dev WebTransport cert hash so the browser can pass it in
	// serverCertificateHashes (Chromium self-signed path — PRD §28).
	hashFile := getenv("TTL_CERT_HASH", "infra/certs/localhost.hash")
	mux.HandleFunc("/cert-hash", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		// Allow the fetch from the COEP:require-corp dev page (Vite sets it for
		// the 5µs clock); without this the cross-origin fetch is blocked.
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		b, err := os.ReadFile(hashFile)
		if err != nil {
			http.Error(w, "no cert hash", http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	})
	httpSrv := &http.Server{Addr: httpAddr, Handler: mux}

	// WebTransport server (separate UDP/QUIC listener).
	wt := &gwtransport.WebTransportServer{
		Addr:     wtAddr,
		CertFile: certFile,
		KeyFile:  keyFile,
		Path:     "/webtransport",
		Run:      handler,
	}

	go func() {
		log.Printf("gateway: WebSocket ws://%s/ws  WebRTC-signal ws://%s/webrtc-signal", httpAddr, httpAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()
	go func() {
		log.Printf("gateway: WebTransport https://%s/webtransport (HTTP-3/QUIC)", wtAddr)
		if err := wt.ListenAndServe(); err != nil {
			log.Fatalf("webtransport server: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Println("gateway: shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}

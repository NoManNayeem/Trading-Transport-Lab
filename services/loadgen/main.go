// Command loadgen is the headless multi-transport load client. It connects over
// the selected transport, asks the gateway to generate a workload profile, and
// records one-way latency / throughput / loss to raw + processed artifacts
// (PRD §20). Both client and gateway share the host monotonic clock, so latency
// is measured directly rather than via RTT/2 (PRD §14).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/tradingtransportlab/ttl/internal/clienttransport"
	"github.com/tradingtransportlab/ttl/internal/runner"
	"github.com/tradingtransportlab/ttl/services/metrics"
)

func dial(ctx context.Context, transport, host string) (clienttransport.Conn, error) {
	switch transport {
	case "websocket":
		return clienttransport.DialWebSocket(ctx, fmt.Sprintf("ws://%s:8080/ws", host))
	case "webrtc":
		return clienttransport.DialWebRTC(ctx, fmt.Sprintf("ws://%s:8080/webrtc-signal", host))
	case "webtransport":
		return clienttransport.DialWebTransport(ctx, fmt.Sprintf("https://%s:8443/webtransport", host))
	default:
		return nil, fmt.Errorf("unknown transport %q", transport)
	}
}

func main() {
	transport := flag.String("transport", "websocket", "websocket|webrtc|webtransport")
	host := flag.String("host", "localhost", "gateway host")
	profile := flag.String("profile", "baseline-50ms", "workload profile name (experiments/<name>.yaml)")
	expID := flag.String("experiment", "EXP-LOCAL", "experiment id")
	dataDir := flag.String("data", "data", "output data directory")
	rawOut := flag.Bool("raw", true, "write raw per-sample JSONL")
	timeout := flag.Duration("timeout", 5*time.Minute, "overall timeout")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	conn, err := dial(ctx, *transport, *host)
	if err != nil {
		log.Fatalf("dial %s: %v", *transport, err)
	}
	defer conn.Close()
	log.Printf("connected over %s; running profile %q as %s", conn.Kind(), *profile, *expID)

	var raw *metrics.RawWriter
	if *rawOut {
		rawPath := filepath.Join(*dataDir, "raw", fmt.Sprintf("%s-%s.jsonl", *expID, *transport))
		raw, err = metrics.NewRawWriter(rawPath)
		if err != nil {
			log.Fatalf("raw writer: %v", err)
		}
	}

	res, err := runner.RunClient(ctx, conn, *expID, *profile, raw)
	_ = raw.Close()
	if err != nil {
		log.Fatalf("run: %v", err)
	}

	procPath := filepath.Join(*dataDir, "processed", fmt.Sprintf("%s-%s.json", *expID, *transport))
	if err := metrics.WriteProcessed(procPath, res); err != nil {
		log.Fatalf("write processed: %v", err)
	}

	o := res.Overall
	fmt.Printf("\n=== %s / %s ===\n", *transport, *profile)
	fmt.Printf("received=%d missing=%d dup=%d reordered=%d loss=%.3f%%\n",
		o.Received, o.Missing, o.Duplicate, o.Reordered, o.LossPercent)
	fmt.Printf("throughput=%.0f msg/s  %.1f MB/s\n", o.MsgsPerSec, o.BytesPerSec/1e6)
	fmt.Printf("latency ms: p50=%.3f p95=%.3f p99=%.3f p99.9=%.3f max=%.3f\n",
		ms(o.Latency.P50Ns), ms(o.Latency.P95Ns), ms(o.Latency.P99Ns), ms(o.Latency.P999Ns), ms(o.Latency.MaxNs))
	fmt.Printf("processed: %s\n", procPath)
}

func ms(ns int64) float64 { return float64(ns) / 1e6 }

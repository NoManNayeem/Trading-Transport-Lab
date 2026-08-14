package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/spf13/cobra"
	"github.com/tradingtransportlab/ttl/internal/clienttransport"
	"github.com/tradingtransportlab/ttl/internal/runner"
	"github.com/tradingtransportlab/ttl/services/metrics"
	"github.com/tradingtransportlab/ttl/services/store"
)

func experimentCmd() *cobra.Command {
	c := &cobra.Command{Use: "experiment", Short: "Run and manage experiments"}

	var (
		transport string
		profile   string
		expID     string
		host      string
		dataDir   string
		reps      int
		raw       bool
		timeout   time.Duration
		settle    time.Duration
	)
	run := &cobra.Command{
		Use:   "run",
		Short: "Run a workload over one transport (or all) and record metrics",
		RunE: func(cmd *cobra.Command, _ []string) error {
			transports := []string{transport}
			if transport == "all" {
				transports = clienttransport.Transports()
			}
			for _, t := range transports {
				var overalls []metrics.StreamResult
				for rep := 1; rep <= reps; rep++ {
					id := expID
					if reps > 1 {
						id = fmt.Sprintf("%s-rep%d", expID, rep)
					}
					// Settle between runs so each repetition is an independent
					// connection and prior QUIC/UDP sockets are fully torn down
					// (avoids reconnect races and benchmark contamination — PRD §34).
					if rep > 1 || len(overalls) > 0 {
						time.Sleep(settle)
					}
					res, err := runOne(t, host, profile, id, dataDir, raw, timeout)
					if err != nil {
						return fmt.Errorf("%s rep%d: %w", t, rep, err)
					}
					overalls = append(overalls, res.Overall)
					printRun(t, profile, rep, res.Overall)
				}
				if reps > 1 {
					printAggregate(t, overalls)
				}
			}
			return nil
		},
	}
	run.Flags().StringVar(&transport, "transport", "all", "websocket|webrtc|webtransport|all")
	run.Flags().StringVar(&profile, "profile", "baseline-50ms", "workload profile name")
	run.Flags().StringVar(&expID, "experiment", "EXP-LOCAL", "experiment id")
	run.Flags().StringVar(&host, "host", "localhost", "gateway host")
	run.Flags().StringVar(&dataDir, "data", "data", "data output directory")
	run.Flags().IntVar(&reps, "repetitions", 1, "repetitions per transport (PRD §33: 10 default, 30 important)")
	run.Flags().BoolVar(&raw, "raw", false, "write raw per-sample JSONL")
	run.Flags().DurationVar(&timeout, "timeout", 5*time.Minute, "per-run timeout")
	run.Flags().DurationVar(&settle, "settle", 500*time.Millisecond, "settle delay between runs")
	c.AddCommand(run, matrixCmd())
	return c
}

func runOne(transport, host, profile, id, dataDir string, raw bool, timeout time.Duration) (metrics.Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := clienttransport.Dial(ctx, transport, host)
	if err != nil {
		// One retry for transient handshake/reconnect failures.
		time.Sleep(300 * time.Millisecond)
		conn, err = clienttransport.Dial(ctx, transport, host)
		if err != nil {
			return metrics.Result{}, fmt.Errorf("dial: %w", err)
		}
	}
	defer conn.Close()

	var rw *metrics.RawWriter
	if raw {
		rw, err = metrics.NewRawWriter(dataPath(dataDir, "raw", fmt.Sprintf("%s-%s.jsonl", id, transport)))
		if err != nil {
			return metrics.Result{}, err
		}
	}
	res, err := runner.RunClient(ctx, conn, id, profile, rw)
	_ = rw.Close()
	if err != nil {
		return metrics.Result{}, err
	}
	if err := metrics.WriteProcessed(dataPath(dataDir, "processed", fmt.Sprintf("%s-%s.json", id, transport)), res); err != nil {
		return metrics.Result{}, err
	}
	// Also persist to SQLite for later list/compare (best-effort; JSON is the source of truth).
	if db, err := store.Open(dataPath(dataDir, "", "ttl.db")); err == nil {
		_, _ = db.Save(res)
		_ = db.Close()
	}
	return res, nil
}

func msf(ns int64) float64 { return float64(ns) / 1e6 }

func printRun(transport, profile string, rep int, o metrics.StreamResult) {
	fmt.Printf("[%-12s rep%d] recv=%d loss=%.3f%% thr=%.0f msg/s  p50=%.3f p99=%.3f p99.9=%.3f ms\n",
		transport, rep, o.Received, o.LossPercent, o.MsgsPerSec,
		msf(o.Latency.P50Ns), msf(o.Latency.P99Ns), msf(o.Latency.P999Ns))
}

// printAggregate reports median and 95% CI across repetitions (PRD §33, §39).
func printAggregate(transport string, os []metrics.StreamResult) {
	p50 := make([]float64, len(os))
	p99 := make([]float64, len(os))
	thr := make([]float64, len(os))
	for i, o := range os {
		p50[i] = msf(o.Latency.P50Ns)
		p99[i] = msf(o.Latency.P99Ns)
		thr[i] = o.MsgsPerSec
	}
	m50, lo50, hi50 := medianCI(p50)
	m99, lo99, hi99 := medianCI(p99)
	mt, _, _ := medianCI(thr)
	fmt.Printf("[%-12s AGG n=%d] p50 median=%.3f (95%%CI %.3f–%.3f)  p99 median=%.3f (95%%CI %.3f–%.3f)  thr median=%.0f msg/s\n",
		transport, len(os), m50, lo50, hi50, m99, lo99, hi99, mt)
}

// medianCI returns median and a normal-approximation 95% confidence interval of
// the mean (mean ± 1.96·sd/√n).
func medianCI(xs []float64) (median, lo, hi float64) {
	if len(xs) == 0 {
		return 0, 0, 0
	}
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		median = sorted[n/2]
	} else {
		median = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	var mean float64
	for _, x := range xs {
		mean += x
	}
	mean /= float64(n)
	var ss float64
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	sd := 0.0
	if n > 1 {
		sd = math.Sqrt(ss / float64(n-1))
	}
	h := 1.96 * sd / math.Sqrt(float64(n))
	return median, mean - h, mean + h
}

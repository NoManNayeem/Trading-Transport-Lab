package main

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// matrixSpec is one A–H experiment definition (experiments/matrix/*.yaml).
type matrixSpec struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Workload    string   `yaml:"workload"`
	Transports  []string `yaml:"transports"`
	Repetitions int      `yaml:"repetitions"`
	Sweep       struct {
		Param  string    `yaml:"param"`
		Values []float64 `yaml:"values"`
	} `yaml:"sweep"`
	Network struct {
		LatencyMs     float64 `yaml:"latency_ms"`
		JitterMs      float64 `yaml:"jitter_ms"`
		LossPercent   float64 `yaml:"loss_percent"`
		BandwidthMbps float64 `yaml:"bandwidth_mbps"`
	} `yaml:"network"`
}

// matrixCmd runs a swept experiment: for each swept value it applies netem,
// runs every transport for N repetitions, then clears netem (PRD §16, §32-33).
func matrixCmd() *cobra.Command {
	var (
		file    string
		iface   string
		host    string
		dataDir string
		raw     bool
		dryRun  bool
	)
	c := &cobra.Command{
		Use:   "matrix",
		Short: "Run a swept A–H experiment across all transports with netem impairment",
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			var spec matrixSpec
			if err := yaml.Unmarshal(b, &spec); err != nil {
				return err
			}
			if spec.Repetitions <= 0 {
				spec.Repetitions = 1
			}
			fmt.Printf("matrix %s: %s\n", spec.Name, spec.Description)
			fmt.Printf("workload=%s transports=%v reps=%d sweep %s=%v\n\n",
				spec.Workload, spec.Transports, spec.Repetitions, spec.Sweep.Param, spec.Sweep.Values)

			for _, v := range spec.Sweep.Values {
				net := spec.Network
				switch spec.Sweep.Param {
				case "latency_ms":
					net.LatencyMs = v
				case "jitter_ms":
					net.JitterMs = v
				case "loss_percent":
					net.LossPercent = v
				case "bandwidth_mbps":
					net.BandwidthMbps = v
				}
				fmt.Printf("--- cell %s=%g (latency=%gms jitter=%gms loss=%g%% bw=%gmbit) ---\n",
					spec.Sweep.Param, v, net.LatencyMs, net.JitterMs, net.LossPercent, net.BandwidthMbps)

				if !dryRun {
					if err := applyImpairment(iface, net.LatencyMs, net.JitterMs, net.LossPercent, net.BandwidthMbps); err != nil {
						return fmt.Errorf("apply netem: %w", err)
					}
				}
				for _, t := range spec.Transports {
					var overalls []streamAgg
					for rep := 1; rep <= spec.Repetitions; rep++ {
						id := fmt.Sprintf("%s-%s%g-rep%d", spec.Name, spec.Sweep.Param, v, rep)
						if dryRun {
							fmt.Printf("[dry-run] would run %s %s rep%d\n", t, id, rep)
							continue
						}
						time.Sleep(300 * time.Millisecond)
						res, err := runOne(t, host, spec.Workload, id, dataDir, raw, 10*time.Minute)
						if err != nil {
							_ = clearImpairment(iface)
							return fmt.Errorf("%s %s: %w", t, id, err)
						}
						o := res.Overall
						overalls = append(overalls, streamAgg{p50: msf(o.Latency.P50Ns), p99: msf(o.Latency.P99Ns), thr: o.MsgsPerSec})
						printRun(t, spec.Workload, rep, o)
					}
					_ = overalls
				}
				if !dryRun {
					_ = clearImpairment(iface)
				}
				fmt.Println()
			}
			return nil
		},
	}
	c.Flags().StringVar(&file, "file", "", "matrix YAML (experiments/matrix/*.yaml)")
	c.Flags().StringVar(&iface, "iface", "eth0", "impaired interface (router-side veth in the netns topology)")
	c.Flags().StringVar(&host, "host", "localhost", "gateway host")
	c.Flags().StringVar(&dataDir, "data", "data", "data output directory")
	c.Flags().BoolVar(&raw, "raw", false, "write raw per-sample JSONL")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "print the plan without applying netem or running")
	_ = c.MarkFlagRequired("file")
	return c
}

type streamAgg struct{ p50, p99, thr float64 }

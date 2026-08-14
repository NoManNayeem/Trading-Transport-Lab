package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
)

// The netem/tc commands only work on Linux (PRD §21-23). On macOS they must be
// run inside the privileged Docker container or a Linux VM. runTC guards this.
func runTC(args ...string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("tc/netem is Linux-only; run this inside the privileged gateway container or a Linux VM (host is %s)", runtime.GOOS)
	}
	cmd := exec.Command("tc", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tc %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	if len(out) > 0 {
		fmt.Print(string(out))
	}
	return nil
}

// applyImpairment programmatically applies netem (+optional tbf bandwidth) — the
// same stack the `network apply` command builds — used by the matrix runner.
func applyImpairment(iface string, latencyMs, jitterMs, lossPct, bwMbps float64) error {
	_ = runTC("qdisc", "del", "dev", iface, "root")
	var latency, jitter, loss, bandwidth string
	if latencyMs > 0 {
		latency = fmt.Sprintf("%gms", latencyMs)
	}
	if jitterMs > 0 {
		jitter = fmt.Sprintf("%gms", jitterMs)
	}
	if lossPct > 0 {
		loss = fmt.Sprintf("%g%%", lossPct)
	}
	if bwMbps > 0 {
		bandwidth = fmt.Sprintf("%gmbit", bwMbps)
	}
	if bandwidth != "" {
		if err := runTC("qdisc", "add", "dev", iface, "root", "handle", "1:",
			"tbf", "rate", bandwidth, "burst", "32kbit", "latency", "400ms"); err != nil {
			return err
		}
		args := []string{"qdisc", "add", "dev", iface, "parent", "1:1", "handle", "10:", "netem"}
		return runTC(appendNetem(args, latency, jitter, loss, "")...)
	}
	if latency == "" && loss == "" {
		return nil // nothing to apply (baseline cell)
	}
	args := []string{"qdisc", "add", "dev", iface, "root", "netem"}
	return runTC(appendNetem(args, latency, jitter, loss, "")...)
}

func clearImpairment(iface string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	return runTC("qdisc", "del", "dev", iface, "root")
}

func networkCmd() *cobra.Command {
	c := &cobra.Command{Use: "network", Short: "Apply/clear network impairment (Linux tc/netem)"}

	var (
		iface     string
		latency   string
		jitter    string
		loss      string
		reorder   string
		bandwidth string
	)
	apply := &cobra.Command{
		Use:   "apply",
		Short: "Apply netem delay/jitter/loss (+optional tbf bandwidth) to an interface",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Clear any existing qdisc (ignore error if none).
			_ = runTC("qdisc", "del", "dev", iface, "root")

			// If bandwidth is set, layer netem under a tbf shaper (LARTC pattern):
			//   root: tbf (rate limit)  ->  leaf: netem (delay/jitter/loss)
			if bandwidth != "" {
				if err := runTC("qdisc", "add", "dev", iface, "root", "handle", "1:",
					"tbf", "rate", bandwidth, "burst", "32kbit", "latency", "400ms"); err != nil {
					return err
				}
				args := []string{"qdisc", "add", "dev", iface, "parent", "1:1", "handle", "10:", "netem"}
				args = appendNetem(args, latency, jitter, loss, reorder)
				return runTC(args...)
			}
			args := []string{"qdisc", "add", "dev", iface, "root", "netem"}
			args = appendNetem(args, latency, jitter, loss, reorder)
			return runTC(args...)
		},
	}
	apply.Flags().StringVar(&iface, "iface", "eth0", "network interface (egress-shaped; apply on both hops for symmetric paths)")
	apply.Flags().StringVar(&latency, "latency", "", "e.g. 50ms")
	apply.Flags().StringVar(&jitter, "jitter", "", "e.g. 10ms (requires --latency)")
	apply.Flags().StringVar(&loss, "loss", "", "e.g. 1%")
	apply.Flags().StringVar(&reorder, "reorder", "", "e.g. 25% 50%")
	apply.Flags().StringVar(&bandwidth, "bandwidth", "", "e.g. 100mbit (adds a tbf shaper)")

	clearCmd := &cobra.Command{
		Use:   "clear",
		Short: "Remove all qdiscs from an interface",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runTC("qdisc", "del", "dev", iface, "root")
		},
	}
	clearCmd.Flags().StringVar(&iface, "iface", "eth0", "network interface")

	show := &cobra.Command{
		Use:   "show",
		Short: "Show the current qdisc configuration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runTC("qdisc", "show", "dev", iface)
		},
	}
	show.Flags().StringVar(&iface, "iface", "eth0", "network interface")

	c.AddCommand(apply, clearCmd, show)
	return c
}

func appendNetem(args []string, latency, jitter, loss, reorder string) []string {
	if latency != "" {
		args = append(args, "delay", latency)
		if jitter != "" {
			args = append(args, jitter, "distribution", "normal")
		}
	}
	if loss != "" {
		args = append(args, "loss", loss)
	}
	if reorder != "" {
		args = append(args, "reorder")
		args = append(args, strings.Fields(reorder)...)
	}
	return args
}

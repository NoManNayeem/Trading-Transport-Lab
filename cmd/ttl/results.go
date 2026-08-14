package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tradingtransportlab/ttl/services/metrics"
	"github.com/tradingtransportlab/ttl/services/store"
)

// loadResult reads one processed result JSON.
func loadResult(path string) (metrics.Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return metrics.Result{}, err
	}
	var r metrics.Result
	err = json.Unmarshal(b, &r)
	return r, err
}

// processedFiles returns processed result paths sorted newest-first.
func processedFiles(dataDir string) ([]string, error) {
	dir := filepath.Join(dataDir, "processed")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type fi struct {
		path string
		mod  int64
	}
	var files []fi
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fi{filepath.Join(dir, e.Name()), info.ModTime().UnixNano()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod > files[j].mod })
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out, nil
}

// selectResults resolves the results to operate on: explicit ids (matching
// data/processed/<id>-*.json), or the latest N files.
func selectResults(dataDir string, ids []string, latest int) ([]metrics.Result, error) {
	var paths []string
	if len(ids) > 0 {
		all, err := processedFiles(dataDir)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			for _, p := range all {
				base := filepath.Base(p)
				if len(base) >= len(id) && base[:len(id)] == id {
					paths = append(paths, p)
				}
			}
		}
	} else {
		all, err := processedFiles(dataDir)
		if err != nil {
			return nil, err
		}
		if latest > len(all) {
			latest = len(all)
		}
		paths = all[:latest]
	}
	var out []metrics.Result
	for _, p := range paths {
		r, err := loadResult(p)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func resultsCmd() *cobra.Command {
	c := &cobra.Command{Use: "results", Short: "Inspect and compare experiment results"}

	var (
		dataDir string
		latest  int
	)
	compare := &cobra.Command{
		Use:   "compare [experiment-ids...]",
		Short: "Print a side-by-side overview table (PRD §19)",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := selectResults(dataDir, args, latest)
			if err != nil {
				return err
			}
			if len(res) == 0 {
				return fmt.Errorf("no results found in %s/processed", dataDir)
			}
			printOverview(res)
			return nil
		},
	}
	compare.Flags().StringVar(&dataDir, "data", "data", "data directory")
	compare.Flags().IntVar(&latest, "latest", 3, "compare the latest N results when no ids given")

	var (
		listData  string
		listLimit int
	)
	list := &cobra.Command{
		Use:   "list",
		Short: "List recent runs stored in SQLite (data/ttl.db)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			db, err := store.Open(filepath.Join(listData, "ttl.db"))
			if err != nil {
				return err
			}
			defer db.Close()
			runs, err := db.List(listLimit)
			if err != nil {
				return err
			}
			if len(runs) == 0 {
				fmt.Println("no runs stored yet")
				return nil
			}
			fmt.Printf("%-5s %-16s %-13s %-14s %8s %8s %8s %10s %8s  %s\n",
				"run", "experiment", "transport", "profile", "p50", "p99", "p99.9", "thr/s", "loss%", "created")
			fmt.Println(strings.Repeat("-", 108))
			for _, r := range runs {
				fmt.Printf("%-5d %-16s %-13s %-14s %7.3f %7.3f %7.3f %9.0f %7.3f  %s\n",
					r.RunID, trunc(r.ExperimentID, 16), r.Transport, trunc(r.Profile, 14),
					msf(r.P50Ns), msf(r.P99Ns), msf(r.P999Ns), r.MsgsPerSec, r.LossPercent, r.CreatedAt)
			}
			return nil
		},
	}
	list.Flags().StringVar(&listData, "data", "data", "data directory (contains ttl.db)")
	list.Flags().IntVar(&listLimit, "limit", 20, "max rows")

	c.AddCommand(compare, list)
	return c
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func printOverview(res []metrics.Result) {
	fmt.Printf("\n%-14s %-14s %8s %8s %8s %8s %12s %8s\n",
		"Transport", "Experiment", "p50", "p95", "p99", "p99.9", "Throughput", "Loss%")
	fmt.Println("--------------------------------------------------------------------------------------------")
	for _, r := range res {
		o := r.Overall
		fmt.Printf("%-14s %-14s %7.3f %7.3f %7.3f %7.3f %10.0f/s %7.3f\n",
			r.Transport, r.ExperimentID,
			msf(o.Latency.P50Ns), msf(o.Latency.P95Ns), msf(o.Latency.P99Ns), msf(o.Latency.P999Ns),
			o.MsgsPerSec, o.LossPercent)
	}
	fmt.Println("(latency in ms; tail p99/p99.9 matter more than the mean — PRD §39)")
}

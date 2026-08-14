// Command ttl is the Trading Transport Lab CLI (PRD §25). It lists transports
// and workloads, runs experiments over each transport, compares results, and
// generates HTML reports.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tradingtransportlab/ttl/internal/clienttransport"
)

func main() {
	root := &cobra.Command{
		Use:   "ttl",
		Short: "Trading Transport Lab — benchmark WebSocket, WebRTC, and WebTransport/QUIC",
	}
	root.AddCommand(transportsCmd(), workloadsCmd(), experimentCmd(), resultsCmd(), reportCmd(), networkCmd())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func transportsCmd() *cobra.Command {
	c := &cobra.Command{Use: "transports", Short: "List available transports"}
	c.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List transport identifiers",
		Run: func(cmd *cobra.Command, _ []string) {
			for _, t := range clienttransport.Transports() {
				fmt.Println(t)
			}
		},
	})
	return c
}

func workloadsCmd() *cobra.Command {
	var dir string
	c := &cobra.Command{Use: "workloads", Short: "List workload profiles"}
	list := &cobra.Command{
		Use:   "list",
		Short: "List workload profiles in the experiments directory",
		RunE: func(cmd *cobra.Command, _ []string) error {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			var names []string
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".yaml") {
					names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
				}
			}
			sort.Strings(names)
			for _, n := range names {
				fmt.Println(n)
			}
			return nil
		},
	}
	list.Flags().StringVar(&dir, "dir", "experiments", "profiles directory")
	c.AddCommand(list)
	return c
}

// dataPath joins the data dir with a subdir and file.
func dataPath(dataDir, sub, name string) string { return filepath.Join(dataDir, sub, name) }

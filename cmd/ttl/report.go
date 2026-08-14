package main

import (
	"fmt"
	"html/template"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tradingtransportlab/ttl/services/metrics"
)

func reportCmd() *cobra.Command {
	var (
		dataDir string
		latest  int
		output  string
		expCSV  string
	)
	gen := &cobra.Command{
		Use:   "generate",
		Short: "Generate a self-contained HTML comparison report (PRD §19)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			var ids []string
			if expCSV != "" {
				ids = strings.Split(expCSV, ",")
			}
			res, err := selectResults(dataDir, ids, latest)
			if err != nil {
				return err
			}
			if len(res) == 0 {
				return fmt.Errorf("no results found")
			}
			// A .svg output renders a browserless, README-embeddable image; any
			// other extension produces the interactive HTML report.
			var content string
			if strings.HasSuffix(output, ".svg") {
				content = renderReportSVG(res)
			} else {
				content, err = renderReport(res)
				if err != nil {
					return err
				}
			}
			if err := os.WriteFile(output, []byte(content), 0o644); err != nil {
				return err
			}
			fmt.Printf("wrote %s (%d results)\n", output, len(res))
			return nil
		},
	}
	gen.Flags().StringVar(&dataDir, "data", "data", "data directory")
	gen.Flags().IntVar(&latest, "latest", 3, "use latest N results if --experiments not given")
	gen.Flags().StringVar(&expCSV, "experiments", "", "comma-separated experiment ids")
	gen.Flags().StringVar(&output, "output", "report.html", "output HTML path")
	c := &cobra.Command{Use: "report", Short: "Generate reports"}
	c.AddCommand(gen)
	return c
}

// --- view models -------------------------------------------------------------

type overviewRow struct {
	Transport, ExperimentID, Profile        string
	P50, P95, P99, P999, Max, Mean          float64
	Throughput, LossPct                     float64
	Received, Missing, Duplicate, Reordered uint64
	Best50, Best99, Best999                 bool // highlight lowest tail per column
}

type streamRow struct {
	Type, Channel                                 string
	Sent, Received, Missing, Duplicate, Reordered uint64
	LossPct                                       float64
	P50, P99, P999                                float64
	MsgsPerSec                                    float64
}

type detailCard struct {
	Transport, ExperimentID, Profile, ClockSync, ClientKind string
	DurationSec                                             float64
	TotalReceived                                           uint64
	Streams                                                 []streamRow
}

// --- SVG bar chart -----------------------------------------------------------

func barSVG(title, unit string, labels []string, values []float64) template.HTML {
	const w, rowH, pad, labelW = 760, 30, 34, 168
	h := pad*2 + rowH*len(values)
	max := 0.0
	for _, v := range values {
		if v > max {
			max = v
		}
	}
	if max == 0 {
		max = 1
	}
	barMax := float64(w - labelW - 110)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg width="%d" height="%d" viewBox="0 0 %d %d" font-family="ui-monospace,monospace" font-size="12.5">`, w, h, w, h)
	fmt.Fprintf(&b, `<text x="6" y="20" font-weight="700" font-size="14" fill="#e6e8ee">%s</text>`, template.HTMLEscapeString(title))
	for i, v := range values {
		y := pad + i*rowH + 12
		bw := v / max * barMax
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" fill="#9aa3b2">%s</text>`, labelW, y+4, template.HTMLEscapeString(labels[i]))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" fill="#4f7cff"/>`, labelW+10, y-8, bw, rowH-14)
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" fill="#e6e8ee">%s %s</text>`, float64(labelW+16)+bw, y+4, trim(v), unit)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

func trim(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.3f", v)
}

// --- template ----------------------------------------------------------------

var reportTmpl = template.Must(template.New("r").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>Trading Transport Lab — Report</title>
<style>
 :root{--bg:#0f1115;--surface:#171a21;--surface2:#1e222b;--border:#2a2f3a;--text:#e6e8ee;--muted:#9aa3b2;--accent:#4f7cff;--ok:#3fb950;--warn:#d29922}
 body{font-family:ui-sans-serif,system-ui,sans-serif;margin:0;background:var(--bg);color:var(--text)}
 .wrap{max-width:1000px;margin:0 auto;padding:2.5rem 1.5rem 4rem}
 h1{font-size:1.5rem;margin:0 0 .25rem} h2{font-size:1.05rem;margin:2rem 0 .5rem}
 .sub{color:var(--muted);margin:.25rem 0 1.5rem}
 .note{color:var(--muted);font-size:.85rem;background:var(--surface);border:1px solid var(--border);border-left:3px solid var(--warn);border-radius:8px;padding:.75rem 1rem;margin:.5rem 0 1rem}
 .card{background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:1rem 1.25rem;margin:1rem 0}
 .chart{background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:1rem;margin:.75rem 0;overflow:auto}
 table{border-collapse:collapse;width:100%;font-variant-numeric:tabular-nums}
 th,td{padding:.45rem .7rem;text-align:right;border-bottom:1px solid var(--border);font-size:.85rem}
 th{color:var(--muted);text-transform:uppercase;letter-spacing:.04em;font-size:.72rem}
 th:first-child,td:first-child{text-align:left}
 tbody tr:last-child td{border-bottom:none}
 .best{color:var(--ok);font-weight:700}
 .meta{display:flex;flex-wrap:wrap;gap:.5rem 1.25rem;color:var(--muted);font-size:.82rem;margin-bottom:.6rem}
 .meta b{color:var(--text);font-weight:600}
 .pill{display:inline-block;background:var(--surface2);border:1px solid var(--border);border-radius:999px;padding:.05rem .55rem;font-size:.75rem}
 code{font-family:ui-monospace,monospace}
</style></head><body><div class="wrap">
<h1>Trading Transport Lab — Benchmark Report</h1>
<p class="sub">{{.Count}} run(s) · latency in milliseconds. Compare tail percentiles (p99 / p99.9) and jitter, not the mean (PRD §39).</p>
<div class="note"><b>Interpretation:</b> a lower p50 does not mean a transport is "better." Trading workloads care about tail latency and jitter. Browser (<code>rtt_half</code>) and headless (<code>true_one_way</code>) latencies are measured differently and must not be compared directly.</div>

<h2>Overview</h2>
<div class="card"><table>
<tr><th>Transport</th><th>Experiment</th><th>Profile</th><th>p50</th><th>mean</th><th>p95</th><th>p99</th><th>p99.9</th><th>max</th><th>msg/s</th><th>recv</th><th>missing</th><th>loss %</th></tr>
{{range .Rows}}<tr>
<td>{{.Transport}}</td><td>{{.ExperimentID}}</td><td>{{.Profile}}</td>
<td{{if .Best50}} class="best"{{end}}>{{printf "%.3f" .P50}}</td>
<td>{{printf "%.3f" .Mean}}</td>
<td>{{printf "%.3f" .P95}}</td>
<td{{if .Best99}} class="best"{{end}}>{{printf "%.3f" .P99}}</td>
<td{{if .Best999}} class="best"{{end}}>{{printf "%.3f" .P999}}</td>
<td>{{printf "%.3f" .Max}}</td>
<td>{{printf "%.0f" .Throughput}}</td>
<td>{{.Received}}</td><td>{{.Missing}}</td><td>{{printf "%.3f" .LossPct}}</td>
</tr>{{end}}
</table></div>

<h2>Charts</h2>
<div class="chart">{{.P50Chart}}</div>
<div class="chart">{{.P99Chart}}</div>
<div class="chart">{{.P999Chart}}</div>
<div class="chart">{{.ThrChart}}</div>
<div class="chart">{{.LossChart}}</div>

<h2>Per-experiment detail</h2>
<p class="sub">Per message class × channel. When high-volume market data raises the tail latency of low-rate orders/executions/risk, that transport lets traffic classes interfere (Experiment G, PRD §16).</p>
{{range .Details}}
<div class="card">
 <div class="meta">
   <span><b>{{.Transport}}</b></span>
   <span>exp <b>{{.ExperimentID}}</b></span>
   <span>profile <b>{{.Profile}}</b></span>
   <span class="pill">{{.ClockSync}}</span>
   <span class="pill">{{.ClientKind}}</span>
   <span>duration <b>{{printf "%.2f" .DurationSec}}s</b></span>
   <span>received <b>{{.TotalReceived}}</b></span>
 </div>
 <table>
 <tr><th>Message type</th><th>Channel</th><th>sent</th><th>recv</th><th>missing</th><th>dup</th><th>reord</th><th>loss %</th><th>p50</th><th>p99</th><th>p99.9</th><th>msg/s</th></tr>
 {{range .Streams}}<tr>
 <td>{{.Type}}</td><td>{{.Channel}}</td><td>{{.Sent}}</td><td>{{.Received}}</td><td>{{.Missing}}</td><td>{{.Duplicate}}</td><td>{{.Reordered}}</td>
 <td>{{printf "%.3f" .LossPct}}</td><td>{{printf "%.3f" .P50}}</td><td>{{printf "%.3f" .P99}}</td><td>{{printf "%.3f" .P999}}</td><td>{{printf "%.0f" .MsgsPerSec}}</td>
 </tr>{{end}}
 </table>
</div>
{{end}}
</div></body></html>`))

func renderReport(res []metrics.Result) (string, error) {
	rows := make([]overviewRow, 0, len(res))
	labels := make([]string, 0, len(res))
	var p50s, p99s, p999s, thrs, losses []float64

	for _, r := range res {
		o := r.Overall
		rows = append(rows, overviewRow{
			Transport: r.Transport, ExperimentID: r.ExperimentID, Profile: r.Profile,
			P50: msf(o.Latency.P50Ns), Mean: msf(o.Latency.MeanNs), P95: msf(o.Latency.P95Ns),
			P99: msf(o.Latency.P99Ns), P999: msf(o.Latency.P999Ns), Max: msf(o.Latency.MaxNs),
			Throughput: o.MsgsPerSec, LossPct: o.LossPercent,
			Received: o.Received, Missing: o.Missing, Duplicate: o.Duplicate, Reordered: o.Reordered,
		})
		labels = append(labels, fmt.Sprintf("%s/%s", r.Transport, r.ExperimentID))
		p50s = append(p50s, msf(o.Latency.P50Ns))
		p99s = append(p99s, msf(o.Latency.P99Ns))
		p999s = append(p999s, msf(o.Latency.P999Ns))
		thrs = append(thrs, o.MsgsPerSec)
		losses = append(losses, o.LossPercent)
	}
	markBest(rows)

	details := make([]detailCard, 0, len(res))
	for _, r := range res {
		dc := detailCard{
			Transport: r.Transport, ExperimentID: r.ExperimentID, Profile: r.Profile,
			ClockSync: r.ClockSync, ClientKind: r.ClientKind, DurationSec: r.DurationSec,
			TotalReceived: r.Overall.Received,
		}
		for _, s := range r.Streams {
			dc.Streams = append(dc.Streams, streamRow{
				Type: shortType(s.Type), Channel: shortChan(s.Channel),
				Sent: s.Sent, Received: s.Received, Missing: s.Missing,
				Duplicate: s.Duplicate, Reordered: s.Reordered, LossPct: s.LossPercent,
				P50: msf(s.Latency.P50Ns), P99: msf(s.Latency.P99Ns), P999: msf(s.Latency.P999Ns),
				MsgsPerSec: s.MsgsPerSec,
			})
		}
		details = append(details, dc)
	}

	var out strings.Builder
	err := reportTmpl.Execute(&out, map[string]any{
		"Count":     len(res),
		"Rows":      rows,
		"Details":   details,
		"P50Chart":  barSVG("p50 latency", "ms", labels, p50s),
		"P99Chart":  barSVG("p99 latency", "ms", labels, p99s),
		"P999Chart": barSVG("p99.9 latency", "ms", labels, p999s),
		"ThrChart":  barSVG("throughput", "msg/s", labels, thrs),
		"LossChart": barSVG("loss", "%", labels, losses),
	})
	return out.String(), err
}

// markBest highlights the lowest p50/p99/p99.9 across rows (visual aid only).
func markBest(rows []overviewRow) {
	if len(rows) == 0 {
		return
	}
	min50, min99, min999 := rows[0].P50, rows[0].P99, rows[0].P999
	for _, r := range rows {
		if r.P50 < min50 {
			min50 = r.P50
		}
		if r.P99 < min99 {
			min99 = r.P99
		}
		if r.P999 < min999 {
			min999 = r.P999
		}
	}
	for i := range rows {
		rows[i].Best50 = rows[i].P50 == min50
		rows[i].Best99 = rows[i].P99 == min99
		rows[i].Best999 = rows[i].P999 == min999
	}
}

func shortType(s string) string { return strings.TrimPrefix(s, "MESSAGE_TYPE_") }
func shortChan(s string) string { return strings.TrimPrefix(s, "CHANNEL_") }

func transportColor(t string) string {
	switch t {
	case "websocket":
		return "#5b8cff"
	case "webrtc":
		return "#3fd07f"
	case "webtransport":
		return "#a371f7"
	}
	return "#9aa3b6"
}

// renderReportSVG produces a standalone, browserless SVG report (title + one
// grouped bar chart per metric). SVG renders in GitHub READMEs and any viewer.
func renderReportSVG(res []metrics.Result) string {
	type metricDef struct {
		title, unit string
		val         func(metrics.Result) float64
	}
	metrics4 := []metricDef{
		{"p50 latency", "ms", func(r metrics.Result) float64 { return msf(r.Overall.Latency.P50Ns) }},
		{"p99 latency", "ms", func(r metrics.Result) float64 { return msf(r.Overall.Latency.P99Ns) }},
		{"p99.9 latency", "ms", func(r metrics.Result) float64 { return msf(r.Overall.Latency.P999Ns) }},
		{"throughput", "msg/s", func(r metrics.Result) float64 { return r.Overall.MsgsPerSec }},
	}

	const W = 900
	const rowH = 26
	const labelW = 210
	const barMax = float64(W - labelW - 120)
	const pad = 24
	sectionH := func(n int) int { return 34 + n*rowH + 14 }

	var b strings.Builder
	totalH := 90
	for range metrics4 {
		totalH += sectionH(len(res))
	}
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="ui-sans-serif,system-ui,sans-serif">`, W, totalH, W, totalH)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="14" fill="#0b0d12"/>`, W, totalH)
	fmt.Fprintf(&b, `<text x="%d" y="40" fill="#e8ebf2" font-size="22" font-weight="700">Trading Transport Lab — Benchmark Report</text>`, pad)
	fmt.Fprintf(&b, `<text x="%d" y="64" fill="#9aa3b6" font-size="13">%d runs · compare p99 / p99.9 and jitter, not the mean (PRD §39)</text>`, pad, len(res))

	y := 90
	for _, m := range metrics4 {
		max := 0.0
		for _, r := range res {
			if v := m.val(r); v > max {
				max = v
			}
		}
		if max == 0 {
			max = 1
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#e8ebf2" font-size="15" font-weight="650">%s</text>`, pad, y+18, m.title)
		ry := y + 34
		for _, r := range res {
			v := m.val(r)
			bw := v / max * barMax
			label := fmt.Sprintf("%s/%s", r.Transport, r.ExperimentID)
			if len(label) > 30 {
				label = label[:30]
			}
			fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" fill="#9aa3b6" font-size="12" font-family="ui-monospace,monospace">%s</text>`,
				labelW, ry+13, template.HTMLEscapeString(label))
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%.1f" height="%d" rx="4" fill="%s"/>`,
				labelW+10, ry+3, bw, rowH-10, transportColor(r.Transport))
			valStr := fmt.Sprintf("%.3f", v)
			if v >= 1000 {
				valStr = fmt.Sprintf("%.0f", v)
			}
			fmt.Fprintf(&b, `<text x="%.1f" y="%d" fill="#e8ebf2" font-size="12" font-family="ui-monospace,monospace">%s %s</text>`,
				float64(labelW+16)+bw, ry+13, valStr, m.unit)
			ry += rowH
		}
		y += sectionH(len(res))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

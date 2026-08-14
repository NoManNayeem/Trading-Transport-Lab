import { useCallback, useEffect, useRef, useState } from "react";
import {
  FiRefreshCw, FiFileText, FiChevronDown, FiChevronRight, FiImage, FiDownload,
} from "react-icons/fi";
import { toPng } from "html-to-image";
import { jsPDF } from "jspdf";
import { TransportIcon } from "./ui";

interface StreamRow {
  type: string; channel: string;
  sent: number; received: number; missing: number; duplicate: number; reordered: number;
  loss_percent: number; msgs_per_sec: number; p50_ns: number; p99_ns: number; p999_ns: number;
}
interface RunDetail {
  run_id: number; experiment_id: string; transport: string; profile: string; clock_sync: string;
  duration_sec: number; received: number; loss_percent: number; msgs_per_sec: number;
  p50_ns: number; p95_ns: number; p99_ns: number; p999_ns: number; created_at: string;
  streams: StreamRow[] | null;
}

const ms = (ns: number) => ns / 1e6;
const shortType = (s: string) => s.replace("MESSAGE_TYPE_", "");
const shortChan = (s: string) => s.replace("CHANNEL_", "");
const T_COLOR: Record<string, string> = { websocket: "#5b8cff", webrtc: "#3fd07f", webtransport: "#a371f7" };

type Metric = "p50" | "p99" | "p999" | "throughput" | "loss";
const METRICS: { id: Metric; label: string; unit: string; get: (r: RunDetail) => number }[] = [
  { id: "p50", label: "p50 latency", unit: "ms", get: (r) => ms(r.p50_ns) },
  { id: "p99", label: "p99 latency", unit: "ms", get: (r) => ms(r.p99_ns) },
  { id: "p999", label: "p99.9 latency", unit: "ms", get: (r) => ms(r.p999_ns) },
  { id: "throughput", label: "throughput", unit: "msg/s", get: (r) => r.msgs_per_sec },
  { id: "loss", label: "loss", unit: "%", get: (r) => r.loss_percent },
];

export function Reports({ host }: { host: string }) {
  const [runs, setRuns] = useState<RunDetail[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState<Record<number, boolean>>({});
  const [metric, setMetric] = useState<Metric>("p99");
  const [busy, setBusy] = useState(false);
  const reportRef = useRef<HTMLDivElement>(null);

  const load = useCallback(async () => {
    setLoading(true); setErr(null);
    try {
      const res = await fetch(`http://${host}:8080/api/results?limit=50`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      setRuns(await res.json());
    } catch (e) {
      setErr(String(e));
    } finally {
      setLoading(false);
    }
  }, [host]);

  useEffect(() => { void load(); }, [load]);

  async function snapshot(): Promise<string> {
    return toPng(reportRef.current!, { backgroundColor: "#0b0d12", pixelRatio: 2, cacheBust: true });
  }
  async function downloadPng() {
    if (!reportRef.current) return;
    setBusy(true);
    try {
      const url = await snapshot();
      const a = document.createElement("a");
      a.href = url; a.download = "ttl-report.png"; a.click();
    } finally { setBusy(false); }
  }
  async function downloadPdf() {
    if (!reportRef.current) return;
    setBusy(true);
    try {
      const url = await snapshot();
      const img = new Image();
      img.src = url;
      await new Promise((r) => (img.onload = r));
      const pdf = new jsPDF({ orientation: img.width > img.height ? "landscape" : "portrait", unit: "px", format: [img.width, img.height] });
      pdf.addImage(url, "PNG", 0, 0, img.width, img.height);
      pdf.save("ttl-report.pdf");
    } finally { setBusy(false); }
  }

  const m = METRICS.find((x) => x.id === metric)!;
  const maxVal = runs.length ? Math.max(...runs.map(m.get), 0.0001) : 1;
  const best99 = runs.length ? Math.min(...runs.map((r) => r.p99_ns)) : 0;
  const best999 = runs.length ? Math.min(...runs.map((r) => r.p999_ns)) : 0;

  return (
    <div>
      <div className="card">
        <div className="field" style={{ justifyContent: "space-between" }}>
          <span className="live" style={{ color: "var(--muted)" }}>
            <FiFileText /> {runs.length} stored run(s) — live from SQLite via the gateway API
          </span>
          <div className="field" style={{ gap: "0.4rem" }}>
            <button onClick={load} disabled={loading}><FiRefreshCw className={loading ? "spin" : ""} /> Refresh</button>
            <button onClick={downloadPng} disabled={busy || !runs.length}><FiImage /> PNG</button>
            <button className="primary" onClick={downloadPdf} disabled={busy || !runs.length}><FiDownload /> PDF</button>
          </div>
        </div>
      </div>

      {err && (
        <div className="note">
          Could not reach <code>http://{host}:8080/api/results</code> ({err}). Ensure the gateway is running and you've done at least one <code>ttl experiment run</code>.
        </div>
      )}
      {!err && runs.length === 0 && !loading && (
        <div className="note">No runs stored yet. Run <code>ttl experiment run --transport all --profile smoke</code>, then refresh.</div>
      )}

      {runs.length > 0 && (
        <div ref={reportRef} style={{ background: "var(--bg)", borderRadius: 14, padding: "0.5rem" }}>
          <div className="card" style={{ marginBottom: "1rem" }}>
            <h3><FiFileText /> Trading Transport Lab — Benchmark Report</h3>
            <p className="hint" style={{ margin: 0 }}>
              {runs.length} runs · latest {runs[0]?.created_at} · tail percentiles (p99 / p99.9) and jitter matter more than the mean (PRD §39).
            </p>
          </div>

          {/* Metric bar chart */}
          <div className="card">
            <div className="field" style={{ marginBottom: "1rem" }}>
              <span className="hint">Compare by</span>
              {METRICS.map((x) => (
                <button key={x.id} className={metric === x.id ? "tab active" : "tab"} onClick={() => setMetric(x.id)}>
                  {x.label}
                </button>
              ))}
            </div>
            <div style={{ display: "grid", gap: "0.5rem" }}>
              {runs.map((r) => {
                const v = m.get(r);
                return (
                  <div key={r.run_id} style={{ display: "grid", gridTemplateColumns: "190px 1fr 90px", alignItems: "center", gap: "0.6rem" }}>
                    <span className="detail" style={{ color: T_COLOR[r.transport] }}>{r.transport}/{r.experiment_id}</span>
                    <div style={{ background: "var(--surface-2)", borderRadius: 6, height: 16, overflow: "hidden" }}>
                      <div style={{ width: `${(v / maxVal) * 100}%`, height: "100%", background: T_COLOR[r.transport] ?? "var(--accent)", borderRadius: 6, transition: "width 0.4s" }} />
                    </div>
                    <span className="detail" style={{ textAlign: "right" }}>{v >= 1000 ? v.toFixed(0) : v.toFixed(3)} {m.unit}</span>
                  </div>
                );
              })}
            </div>
          </div>

          {/* Detail table */}
          <div className="card" style={{ padding: 0, overflow: "hidden" }}>
            <table>
              <thead>
                <tr>
                  <th></th><th>Transport</th><th>Experiment</th><th>Profile</th>
                  <th>p50</th><th>p95</th><th>p99</th><th>p99.9</th><th>msg/s</th><th>loss %</th><th>when</th>
                </tr>
              </thead>
              <tbody>
                {runs.map((r) => {
                  const isOpen = open[r.run_id];
                  return (
                    <>
                      <tr key={r.run_id} onClick={() => setOpen((o) => ({ ...o, [r.run_id]: !o[r.run_id] }))} style={{ cursor: "pointer" }}>
                        <td>{isOpen ? <FiChevronDown /> : <FiChevronRight />}</td>
                        <td className={`transport-name tn-${r.transport}`}><TransportIcon t={r.transport} />{r.transport}</td>
                        <td>{r.experiment_id}</td>
                        <td>{r.profile}</td>
                        <td>{ms(r.p50_ns).toFixed(3)}</td>
                        <td>{ms(r.p95_ns).toFixed(3)}</td>
                        <td className={r.p99_ns === best99 ? "up" : ""} style={{ fontWeight: r.p99_ns === best99 ? 700 : 400 }}>{ms(r.p99_ns).toFixed(3)}</td>
                        <td className={r.p999_ns === best999 ? "up" : ""} style={{ fontWeight: r.p999_ns === best999 ? 700 : 400 }}>{ms(r.p999_ns).toFixed(3)}</td>
                        <td>{Math.round(r.msgs_per_sec).toLocaleString()}</td>
                        <td>{r.loss_percent.toFixed(3)}</td>
                        <td className="hint">{r.created_at}</td>
                      </tr>
                      {isOpen && (r.streams ?? []).map((s, i) => (
                        <tr key={`${r.run_id}-${i}`} style={{ background: "rgba(255,255,255,0.02)" }}>
                          <td></td>
                          <td colSpan={3} className="detail">{shortType(s.type)} · {shortChan(s.channel)}</td>
                          <td className="detail">{ms(s.p50_ns).toFixed(3)}</td>
                          <td className="detail">recv {s.received}</td>
                          <td className="detail">{ms(s.p99_ns).toFixed(3)}</td>
                          <td className="detail">{ms(s.p999_ns).toFixed(3)}</td>
                          <td className="detail">{Math.round(s.msgs_per_sec).toLocaleString()}</td>
                          <td className="detail">{s.loss_percent.toFixed(3)}</td>
                          <td className="detail">miss {s.missing}</td>
                        </tr>
                      ))}
                    </>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
      <p className="hint">Click a row for its per-message-class breakdown. Export the whole report as PNG or PDF above.</p>
    </div>
  );
}

import { useState } from "react";
import { FiSearch, FiPlay, FiCpu } from "react-icons/fi";
import { connect, type BrowserConn } from "./transports";
import { MessageType, nowNs, type TransportSupport } from "./protocol";
import { TransportIcon, StatusPill, Badge } from "./ui";

type Row = { status: string; detail: string };
const TRANSPORTS = ["websocket", "webrtc", "webtransport"] as const;

export function Benchmark({ support, host }: { support: TransportSupport; host: string }) {
  const [rows, setRows] = useState<Record<string, Row>>({});
  const set = (t: string, r: Row) => setRows((p) => ({ ...p, [t]: r }));

  // RTT probe → one-way ≈ RTT/2 (browser clock is independent of the server's).
  async function probe(t: string) {
    set(t, { status: "connecting…", detail: "" });
    let conn: BrowserConn;
    try {
      conn = await connect(t, host);
    } catch (e) {
      set(t, { status: "unavailable", detail: String(e) });
      return;
    }
    const pending = new Map<number, number>();
    const rtts: number[] = [];
    conn.onMessage((env) => {
      if (env.messageType === MessageType.PONG) {
        const t0 = pending.get(Number(env.sequenceNumber));
        if (t0 !== undefined) rtts.push(performance.now() - t0);
      }
    });
    const N = 30;
    for (let i = 0; i < N; i++) {
      pending.set(i, performance.now());
      conn.sendStream({ sequenceNumber: BigInt(i), messageType: MessageType.PING, tSendNs: nowNs() });
      await sleep(15);
    }
    await sleep(200);
    conn.close();
    if (rtts.length === 0) {
      set(t, { status: "no reply", detail: "connected but no PONG received" });
      return;
    }
    rtts.sort((a, b) => a - b);
    const p50 = rtts[Math.floor(rtts.length / 2)];
    set(t, { status: "ok", detail: `${rtts.length}/${N} PONGs · RTT p50 ${p50.toFixed(3)}ms · one-way≈${(p50 / 2).toFixed(3)}ms` });
  }

  // Workload receive: stream a profile server→client, count messages + loss.
  async function runWorkload(t: string, profile = "smoke") {
    set(t, { status: "connecting…", detail: "" });
    let conn: BrowserConn;
    try {
      conn = await connect(t, host);
    } catch (e) {
      set(t, { status: "unavailable", detail: String(e) });
      return;
    }
    let received = 0, maxSeq = -1, done = false;
    const seen = new Set<number>();
    conn.onMessage((env) => {
      if (env.messageType === MessageType.CONTROL) { done = true; return; }
      received++;
      const s = Number(env.sequenceNumber);
      seen.add(s);
      if (s > maxSeq) maxSeq = s;
    });
    const startPayload = new TextEncoder().encode(JSON.stringify({ experiment_id: "EXP-BROWSER", profile }));
    conn.sendStream({ messageType: MessageType.CONTROL, tSendNs: nowNs(), payload: startPayload });
    const t0 = performance.now();
    const tick = setInterval(() => {
      const secs = (performance.now() - t0) / 1000;
      const missing = Math.max(0, maxSeq + 1 - seen.size);
      set(t, { status: done ? "done" : "running…", detail: `recv=${received} distinct=${seen.size} missing=${missing} rate=${(received / secs).toFixed(0)}/s` });
      if (done) { clearInterval(tick); conn.close(); }
    }, 250);
  }

  return (
    <div>
      <section className="card">
        <h3><FiCpu /> Feature detection (PRD §10)</h3>
        <ul className="features">
          <li><span className="name">WebSocket</span> <Badge ok={support.websocket} /></li>
          <li><span className="name">WebRTC</span> <Badge ok={support.webrtc} /></li>
          <li><span className="name">WebTransport</span> <Badge ok={support.webtransport} /></li>
          <li>
            <span className="name">crossOriginIsolated</span> <Badge ok={support.crossOriginIsolated} />
            <span className="hint">{support.crossOriginIsolated ? "5µs" : "100µs"} performance.now() resolution</span>
          </li>
        </ul>
      </section>

      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        <table>
          <thead><tr><th>Transport</th><th>Actions</th><th>Status</th><th>Detail</th></tr></thead>
          <tbody>
            {TRANSPORTS.map((t) => {
              const available = support[t];
              const r = rows[t];
              const status = available ? r?.status ?? "—" : "unsupported";
              return (
                <tr key={t}>
                  <td className={`transport-name tn-${t}`}><TransportIcon t={t} />{t}</td>
                  <td>
                    <button className="primary" disabled={!available} onClick={() => probe(t)}><FiSearch /> Probe RTT</button>
                    <button disabled={!available} onClick={() => runWorkload(t)}><FiPlay /> Run workload</button>
                  </td>
                  <td><StatusPill status={status} /></td>
                  <td className="detail">{r?.detail ?? ""}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

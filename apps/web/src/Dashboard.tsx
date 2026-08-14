import { useEffect, useRef, useState } from "react";
import { FiPlay, FiSquare, FiActivity, FiTrendingUp, FiAlertTriangle, FiHash } from "react-icons/fi";
import { Chart } from "./Chart";
import { startLive, CLASS_NAMES, type Snapshot, type LiveHandle } from "./live";
import { MessageType } from "./protocol";

const CLASSES = [
  CLASS_NAMES[MessageType.MARKET_DATA],
  CLASS_NAMES[MessageType.NEW_ORDER],
  CLASS_NAMES[MessageType.EXECUTION_REPORT],
  CLASS_NAMES[MessageType.RISK_UPDATE],
];
const MAX_POINTS = 240; // ~60s at 250ms

export function Dashboard({ host, autostart = false }: { host: string; autostart?: boolean }) {
  const [transport, setTransport] = useState("websocket");
  const [profile, setProfile] = useState("smoke");
  const [running, setRunning] = useState(false);
  const [snap, setSnap] = useState<Snapshot | null>(null);
  const [data, setData] = useState<number[][]>([[], [], [], [], [], []]); // xs + 4 classes + total
  const handle = useRef<LiveHandle | null>(null);
  const buf = useRef<number[][]>([[], [], [], [], [], []]);

  // Auto-start (used for deep-links / headless screenshots).
  useEffect(() => {
    if (autostart) void start();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autostart]);

  async function start() {
    if (running) return;
    buf.current = [[], [], [], [], [], []];
    setData(buf.current.map((a) => [...a]));
    setRunning(true);
    try {
      handle.current = await startLive(transport, host, profile, (s) => {
        setSnap(s);
        const cols = buf.current;
        cols[0].push(+s.elapsedSec.toFixed(2));
        CLASSES.forEach((name, i) => cols[i + 1].push(Math.round(s.perClass[name]?.rate ?? 0)));
        cols[5].push(Math.round(s.totalRate));
        if (cols[0].length > MAX_POINTS) cols.forEach((c) => c.shift());
        setData(cols.map((a) => [...a]));
        if (s.done) stop();
      });
    } catch (e) {
      alert(`connect failed: ${e}`);
      setRunning(false);
    }
  }
  function stop() {
    handle.current?.stop();
    handle.current = null;
    setRunning(false);
  }

  return (
    <div>
      <div className="card">
        <div className="field" style={{ marginBottom: 0, flexWrap: "wrap" }}>
          <label>Transport</label>
          <select value={transport} onChange={(e) => setTransport(e.target.value)} disabled={running}>
            <option value="websocket">websocket</option>
            <option value="webrtc">webrtc</option>
            <option value="webtransport">webtransport</option>
          </select>
          <label>Profile</label>
          <select value={profile} onChange={(e) => setProfile(e.target.value)} disabled={running}>
            <option value="smoke">smoke</option>
            <option value="normal-market">normal-market</option>
          </select>
          {!running ? (
            <button className="primary" onClick={start}><FiPlay /> Start</button>
          ) : (
            <button className="danger" onClick={stop}><FiSquare /> Stop</button>
          )}
          {running && <span className="live"><span className="dot" /> LIVE</span>}
          {snap && <span className="hint">elapsed {snap.elapsedSec.toFixed(1)}s</span>}
        </div>
      </div>

      <div className="tiles">
        <div className="tile">
          <div className="label"><FiTrendingUp /> total rate</div>
          <div className="value">{Math.round(snap?.totalRate ?? 0).toLocaleString()} <small>msg/s</small></div>
        </div>
        <div className="tile">
          <div className="label"><FiHash /> received</div>
          <div className="value">{(snap?.totalCount ?? 0).toLocaleString()}</div>
        </div>
        <div className="tile">
          <div className="label"><FiAlertTriangle /> missing</div>
          <div className="value">{CLASSES.reduce((a, n) => a + (snap?.perClass[n]?.missing ?? 0), 0)}</div>
        </div>
        <div className="tile">
          <div className="label"><FiActivity /> transport</div>
          <div className="value" style={{ fontSize: "1.1rem" }}>{transport}</div>
        </div>
      </div>

      <div className="card">
        <Chart
          title="Throughput by message class"
          yLabel="msg/s"
          seriesLabels={[...CLASSES, "total"]}
          data={data}
        />
      </div>

      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        <table>
          <thead>
            <tr><th>Message class</th><th>received</th><th>missing</th><th>rate (msg/s)</th><th>bytes</th></tr>
          </thead>
          <tbody>
            {CLASSES.map((name) => {
              const c = snap?.perClass[name];
              return (
                <tr key={name}>
                  <td className="transport-name">{name}</td>
                  <td>{c?.count.toLocaleString() ?? "—"}</td>
                  <td>{c?.missing ?? "—"}</td>
                  <td>{c ? Math.round(c.rate).toLocaleString() : "—"}</td>
                  <td>{c ? (c.bytes / 1e6).toFixed(2) + " MB" : "—"}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="hint">
        Live per-class throughput and loss (server→client). One-way latency needs the shared-clock
        headless client (<code>ttl experiment run</code>); the browser measures RTT/2 on the Benchmark page.
      </p>
    </div>
  );
}

import { useEffect, useRef, useState } from "react";
import {
  FiPlay, FiSquare, FiTrendingUp, FiClipboard, FiShield, FiArrowUp, FiArrowDown,
} from "react-icons/fi";
import { startLive, CLASS_NAMES, type Snapshot, type LiveHandle } from "./live";
import { MessageType } from "./protocol";

// NOTE: workload payloads are deterministic synthetic bytes (for reproducible
// benchmarks), so this terminal is COSMETIC — prices/orders are illustrative and
// derived from live message *counts*, not real market data. It exists to make
// the message flow tangible, not to convey trading information.

const SYMBOLS = [
  { sym: "AAPL", base: 227.5 },
  { sym: "MSFT", base: 431.2 },
  { sym: "NVDA", base: 121.8 },
  { sym: "BTC", base: 68210 },
];

interface BlotterRow { id: number; side: string; sym: string; qty: number; px: string; }

export function Terminal({ host, autostart = false }: { host: string; autostart?: boolean }) {
  const [transport, setTransport] = useState("websocket");
  const [running, setRunning] = useState(false);
  const [snap, setSnap] = useState<Snapshot | null>(null);
  const [blotter, setBlotter] = useState<BlotterRow[]>([]);
  const handle = useRef<LiveHandle | null>(null);
  const lastOrders = useRef(0);
  const rowId = useRef(0);

  useEffect(() => {
    if (autostart) void start();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autostart]);

  const md = () => snap?.perClass[CLASS_NAMES[MessageType.MARKET_DATA]];
  const ord = () => snap?.perClass[CLASS_NAMES[MessageType.NEW_ORDER]];
  const exe = () => snap?.perClass[CLASS_NAMES[MessageType.EXECUTION_REPORT]];
  const risk = () => snap?.perClass[CLASS_NAMES[MessageType.RISK_UPDATE]];

  const price = (i: number) => {
    const c = md()?.count ?? 0;
    return SYMBOLS[i].base * (1 + 0.02 * Math.sin(c / 37 + i));
  };

  async function start() {
    if (running) return;
    setBlotter([]);
    lastOrders.current = 0;
    setRunning(true);
    try {
      handle.current = await startLive(transport, host, "smoke", (s) => {
        setSnap(s);
        const o = s.perClass[CLASS_NAMES[MessageType.NEW_ORDER]]?.count ?? 0;
        const delta = o - lastOrders.current;
        lastOrders.current = o;
        if (delta > 0) {
          const i = o % SYMBOLS.length;
          const row: BlotterRow = {
            id: rowId.current++,
            side: o % 2 === 0 ? "BUY" : "SELL",
            sym: SYMBOLS[i].sym,
            qty: 10 + (o % 90),
            px: price(i).toFixed(2),
          };
          setBlotter((b) => [row, ...b].slice(0, 12));
        }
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
      <div className="note" style={{ borderLeftColor: "var(--warn)" }}>
        <b>Synthetic / illustrative.</b> Values are derived from live message counts, not real market
        data — the workload payloads are deterministic random bytes. This screen shows message flow only.
      </div>

      <div className="card">
        <div className="field" style={{ marginBottom: 0 }}>
          <label>Transport</label>
          <select value={transport} onChange={(e) => setTransport(e.target.value)} disabled={running}>
            <option value="websocket">websocket</option>
            <option value="webrtc">webrtc</option>
            <option value="webtransport">webtransport</option>
          </select>
          {!running ? <button className="primary" onClick={start}><FiPlay /> Start feed</button> : <button className="danger" onClick={stop}><FiSquare /> Stop</button>}
          {running && <span className="live"><span className="dot" /> LIVE</span>}
          {snap && <span className="hint">{snap.totalCount.toLocaleString()} msgs · {Math.round(snap.totalRate).toLocaleString()} msg/s</span>}
        </div>
      </div>

      <div className="term-grid">
        <div className="card">
          <h3><FiTrendingUp /> Market data</h3>
          <table>
            <thead><tr><th>Symbol</th><th>Price</th><th>Δ</th></tr></thead>
            <tbody>
              {SYMBOLS.map((s, i) => {
                const p = price(i);
                const up = Math.sin((md()?.count ?? 0) / 37 + i) >= 0;
                return (
                  <tr key={s.sym}>
                    <td className="transport-name">{s.sym}</td>
                    <td>{p.toFixed(2)}</td>
                    <td className={up ? "up" : "down"}>{up ? <FiArrowUp /> : <FiArrowDown />}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <p className="hint">market_data rate {Math.round(md()?.rate ?? 0).toLocaleString()} msg/s · missing {md()?.missing ?? 0}</p>
        </div>

        <div className="card">
          <h3><FiClipboard /> Order blotter</h3>
          <table>
            <thead><tr><th>Side</th><th>Symbol</th><th>Qty</th><th>Px</th></tr></thead>
            <tbody>
              {blotter.length === 0 && <tr><td colSpan={4} className="hint">waiting for orders…</td></tr>}
              {blotter.map((r) => (
                <tr key={r.id} className="blotter-row">
                  <td className={r.side === "BUY" ? "up" : "down"}>{r.side}</td>
                  <td>{r.sym}</td><td>{r.qty}</td><td>{r.px}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="card">
          <h3><FiShield /> Positions & risk</h3>
          <ul className="features">
            <li><span className="name">Orders</span> <b>{ord()?.count?.toLocaleString() ?? 0}</b></li>
            <li><span className="name">Executions</span> <b>{exe()?.count?.toLocaleString() ?? 0}</b></li>
            <li><span className="name">Risk updates</span> <b>{risk()?.count?.toLocaleString() ?? 0}</b></li>
            <li><span className="name">Open notional</span> <b>${(((exe()?.count ?? 0) * 1234) / 1000).toFixed(1)}k</b></li>
          </ul>
        </div>
      </div>
    </div>
  );
}

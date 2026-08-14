import { useMemo, useState } from "react";
import { detectSupport } from "./protocol";
import { Benchmark } from "./Benchmark";
import { Dashboard } from "./Dashboard";
import { Terminal } from "./Terminal";

type View = "benchmark" | "dashboard" | "terminal";

const TABS: { id: View; label: string }[] = [
  { id: "benchmark", label: "Benchmark" },
  { id: "dashboard", label: "Live dashboard" },
  { id: "terminal", label: "Trading terminal" },
];

export function App() {
  const support = useMemo(() => detectSupport(), []);
  const [host, setHost] = useState("localhost");
  const [view, setView] = useState<View>("benchmark");

  return (
    <div className="app">
      <h1>Trading Transport Lab</h1>
      <p className="subtitle">
        Browser client — WebSocket, WebRTC DataChannel, and WebTransport/QUIC over one protocol.
      </p>

      <nav className="nav">
        {TABS.map((t) => (
          <button
            key={t.id}
            className={view === t.id ? "tab active" : "tab"}
            onClick={() => setView(t.id)}
          >
            {t.label}
          </button>
        ))}
        <div className="field nav-host">
          <label htmlFor="host">Gateway host</label>
          <input id="host" value={host} onChange={(e) => setHost(e.target.value)} />
        </div>
      </nav>

      {view === "benchmark" && <Benchmark support={support} host={host} />}
      {view === "dashboard" && <Dashboard host={host} />}
      {view === "terminal" && <Terminal host={host} />}
    </div>
  );
}

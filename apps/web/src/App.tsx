import { useMemo, useState } from "react";
import { FiActivity, FiZap, FiBarChart2, FiTrendingUp, FiServer, FiFileText } from "react-icons/fi";
import { detectSupport } from "./protocol";
import { Benchmark } from "./Benchmark";
import { Dashboard } from "./Dashboard";
import { Terminal } from "./Terminal";
import { Reports } from "./Reports";

type View = "benchmark" | "dashboard" | "terminal" | "reports";

const TABS: { id: View; label: string; icon: React.ReactNode }[] = [
  { id: "benchmark", label: "Benchmark", icon: <FiZap /> },
  { id: "dashboard", label: "Live dashboard", icon: <FiBarChart2 /> },
  { id: "terminal", label: "Trading terminal", icon: <FiTrendingUp /> },
  { id: "reports", label: "Reports", icon: <FiFileText /> },
];

// URL params allow deep-linking a tab (?view=dashboard) and auto-starting live
// pages (?auto=1) — also used to capture screenshots headlessly.
const params = new URLSearchParams(window.location.search);
const initialView = (params.get("view") as View) || "benchmark";
const autostart = params.get("auto") === "1";

export function App() {
  const support = useMemo(() => detectSupport(), []);
  const [host, setHost] = useState("localhost");
  const [view, setView] = useState<View>(
    TABS.some((t) => t.id === initialView) ? initialView : "benchmark",
  );

  return (
    <div className="app">
      <div className="brand">
        <span className="logo"><FiActivity size={22} /></span>
        <h1>Trading Transport Lab</h1>
      </div>
      <p className="subtitle">
        WebSocket · WebRTC DataChannel · WebTransport/QUIC — one protocol, three transports, side by side.
      </p>

      <nav className="nav">
        {TABS.map((t) => (
          <button key={t.id} className={view === t.id ? "tab active" : "tab"} onClick={() => setView(t.id)}>
            {t.icon}
            {t.label}
          </button>
        ))}
        <div className="field nav-host">
          <label htmlFor="host"><FiServer /> host</label>
          <input id="host" value={host} onChange={(e) => setHost(e.target.value)} />
        </div>
      </nav>

      {view === "benchmark" && <Benchmark support={support} host={host} />}
      {view === "dashboard" && <Dashboard host={host} autostart={autostart} />}
      {view === "terminal" && <Terminal host={host} autostart={autostart} />}
      {view === "reports" && <Reports host={host} />}
    </div>
  );
}

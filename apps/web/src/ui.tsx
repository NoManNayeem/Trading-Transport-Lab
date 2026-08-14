// Shared UI atoms: transport icons, status pills, badges.
import type { JSX } from "react";
import {
  FiLink, FiRadio, FiZap, FiCheckCircle, FiXCircle, FiLoader, FiActivity,
} from "react-icons/fi";

export function TransportIcon({ t }: { t: string }): JSX.Element {
  if (t === "websocket") return <FiLink />;
  if (t === "webrtc") return <FiRadio />;
  if (t === "webtransport") return <FiZap />;
  return <FiActivity />;
}

// statusClass normalizes a status string to a CSS class ("connecting…" → "connecting").
export function statusClass(status: string): string {
  return status.replace(/[^a-z]/gi, "").toLowerCase();
}

export function StatusPill({ status }: { status: string }): JSX.Element {
  const cls = statusClass(status);
  let icon: JSX.Element | null = null;
  if (cls === "ok" || cls === "done") icon = <FiCheckCircle />;
  else if (cls === "running" || cls === "connecting") icon = <FiLoader className="spin" />;
  else if (cls === "unavailable" || cls === "unsupported" || cls === "error" || cls === "noreply")
    icon = <FiXCircle />;
  return (
    <span className={`status ${cls}`}>
      {icon}
      {status}
    </span>
  );
}

export function Badge({ ok }: { ok: boolean }): JSX.Element {
  return (
    <span className={`badge ${ok ? "yes" : "no"}`}>
      {ok ? <FiCheckCircle /> : <FiXCircle />}
      {ok ? "yes" : "no"}
    </span>
  );
}

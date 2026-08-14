// Live workload session for the Dashboard and Terminal pages. Connects a
// transport, asks the gateway to stream a profile, and emits periodic snapshots
// of per-message-class throughput and loss. Runs on the main thread because
// RTCPeerConnection is not available in Web Workers (so a worker+OffscreenCanvas
// split would only work for WS/WebTransport — noted as a future optimization).
import { connect, type BrowserConn } from "./transports";
import { MessageType, nowNs } from "./protocol";

export const CLASS_NAMES: Record<number, string> = {
  [MessageType.MARKET_DATA]: "market_data",
  [MessageType.NEW_ORDER]: "orders",
  [MessageType.EXECUTION_REPORT]: "executions",
  [MessageType.RISK_UPDATE]: "risk",
};

export interface ClassStat {
  count: number; // cumulative distinct-ish (uses maxSeq)
  bytes: number;
  maxSeq: number;
  missing: number;
  rate: number; // instantaneous msg/s over the last tick
}

export interface Snapshot {
  elapsedSec: number;
  perClass: Record<string, ClassStat>;
  totalRate: number;
  totalCount: number;
  done: boolean;
}

export interface LiveHandle {
  stop: () => void;
}

// startLive connects, sends START for the given profile, and invokes onSnapshot
// roughly every `intervalMs`. Returns a handle to stop early.
export async function startLive(
  transport: string,
  host: string,
  profile: string,
  onSnapshot: (s: Snapshot) => void,
  intervalMs = 250,
): Promise<LiveHandle> {
  const conn: BrowserConn = await connect(transport, host);

  const cum: Record<string, { count: number; bytes: number; maxSeq: number }> = {};
  for (const name of Object.values(CLASS_NAMES)) cum[name] = { count: 0, bytes: 0, maxSeq: -1 };
  let done = false;
  const prev: Record<string, number> = {};

  conn.onMessage((env) => {
    if (env.messageType === MessageType.CONTROL) {
      done = true;
      return;
    }
    const name = CLASS_NAMES[env.messageType];
    if (!name) return;
    const c = cum[name];
    c.count++;
    c.bytes += env.payload.length;
    const s = Number(env.sequenceNumber);
    if (s > c.maxSeq) c.maxSeq = s;
  });

  const startPayload = new TextEncoder().encode(
    JSON.stringify({ experiment_id: "EXP-BROWSER-LIVE", profile }),
  );
  conn.sendStream({ messageType: MessageType.CONTROL, tSendNs: nowNs(), payload: startPayload });

  const t0 = performance.now();
  let lastT = t0;
  const timer = setInterval(() => {
    const now = performance.now();
    const dt = (now - lastT) / 1000;
    lastT = now;
    const perClass: Record<string, ClassStat> = {};
    let totalRate = 0;
    let totalCount = 0;
    for (const name of Object.values(CLASS_NAMES)) {
      const c = cum[name];
      const distinct = c.maxSeq + 1 > c.count ? c.count : c.maxSeq + 1;
      const missing = Math.max(0, c.maxSeq + 1 - distinct);
      const rate = dt > 0 ? (c.count - (prev[name] ?? 0)) / dt : 0;
      prev[name] = c.count;
      perClass[name] = { count: c.count, bytes: c.bytes, maxSeq: c.maxSeq, missing, rate };
      totalRate += rate;
      totalCount += c.count;
    }
    onSnapshot({ elapsedSec: (now - t0) / 1000, perClass, totalRate, totalCount, done });
    if (done) {
      clearInterval(timer);
      conn.close();
    }
  }, intervalMs);

  return {
    stop: () => {
      clearInterval(timer);
      conn.close();
    },
  };
}

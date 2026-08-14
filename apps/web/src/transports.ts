// Browser-side implementations of the three benchmark transports behind one
// interface, mirroring the Go client (internal/clienttransport).
import { encode, decode, Channel, type Envelope, type EnvelopeInit } from "./protocol";

export interface BrowserConn {
  kind: string;
  sendStream(env: EnvelopeInit): void;
  sendDatagram(env: EnvelopeInit): void;
  onMessage(cb: (env: Envelope) => void): void;
  close(): void;
}

// --- WebSocket ---------------------------------------------------------------

export async function connectWebSocket(host: string): Promise<BrowserConn> {
  const ws = new WebSocket(`ws://${host}:8080/ws`);
  ws.binaryType = "arraybuffer";
  await new Promise<void>((res, rej) => {
    ws.onopen = () => res();
    ws.onerror = () => rej(new Error("websocket connect failed"));
  });
  let cb: (env: Envelope) => void = () => {};
  ws.onmessage = (ev) => cb(decode(new Uint8Array(ev.data as ArrayBuffer)));
  return {
    kind: "websocket",
    sendStream: (env) => ws.send(encode({ ...env, channel: Channel.STREAM })),
    // WebSocket has no unreliable path → falls back to the reliable channel.
    sendDatagram: (env) => ws.send(encode({ ...env, channel: Channel.STREAM })),
    onMessage: (fn) => (cb = fn),
    close: () => ws.close(),
  };
}

// --- WebTransport ------------------------------------------------------------

function hexToBytes(hex: string): Uint8Array<ArrayBuffer> {
  const clean = hex.trim();
  const out = new Uint8Array(clean.length / 2);
  for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.substr(i * 2, 2), 16);
  return out;
}

export async function connectWebTransport(host: string): Promise<BrowserConn> {
  // Fetch the dev cert hash for the Chromium serverCertificateHashes path.
  let hashes: WebTransportHash[] | undefined;
  try {
    const hex = await (await fetch(`http://${host}:8080/cert-hash`)).text();
    hashes = [{ algorithm: "sha-256", value: hexToBytes(hex) }];
  } catch {
    hashes = undefined; // fall back to a publicly-trusted cert if configured
  }
  const wt = new WebTransport(`https://${host}:8443/webtransport`, {
    serverCertificateHashes: hashes,
    allowPooling: false, // required with serverCertificateHashes
  });
  await wt.ready;

  // One reliable bidirectional stream (matches the Go client + gateway).
  const stream = await wt.createBidirectionalStream();
  const writer = stream.writable.getWriter();
  const reader = stream.readable.getReader();

  let cb: (env: Envelope) => void = () => {};

  // Length-framed reader for the reliable stream.
  (async () => {
    let buf = new Uint8Array(0);
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf = concat(buf, value);
      for (;;) {
        if (buf.length < 4) break;
        const n = (buf[0] << 24) | (buf[1] << 16) | (buf[2] << 8) | buf[3];
        if (buf.length < 4 + n) break;
        cb(decode(buf.subarray(4, 4 + n)));
        buf = buf.subarray(4 + n);
      }
    }
  })();

  // Datagram reader for loss-tolerant traffic.
  (async () => {
    const dr = wt.datagrams.readable.getReader();
    for (;;) {
      const { value, done } = await dr.read();
      if (done) break;
      cb(decode(value));
    }
  })();

  const dgWriter = wt.datagrams.writable.getWriter();

  return {
    kind: "webtransport",
    sendStream: (env) => {
      const b = encode({ ...env, channel: Channel.STREAM });
      const framed = new Uint8Array(4 + b.length);
      framed[0] = (b.length >>> 24) & 0xff;
      framed[1] = (b.length >>> 16) & 0xff;
      framed[2] = (b.length >>> 8) & 0xff;
      framed[3] = b.length & 0xff;
      framed.set(b, 4);
      void writer.write(framed);
    },
    sendDatagram: (env) => void dgWriter.write(encode({ ...env, channel: Channel.DATAGRAM })),
    onMessage: (fn) => (cb = fn),
    close: () => wt.close(),
  };
}

function concat(a: Uint8Array<ArrayBufferLike>, b: Uint8Array<ArrayBufferLike>): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(a.length + b.length);
  out.set(a, 0);
  out.set(b, a.length);
  return out;
}

// --- WebRTC ------------------------------------------------------------------

export async function connectWebRTC(host: string): Promise<BrowserConn> {
  const ws = new WebSocket(`ws://${host}:8080/webrtc-signal`);
  await new Promise<void>((res, rej) => {
    ws.onopen = () => res();
    ws.onerror = () => rej(new Error("signaling connect failed"));
  });

  const pc = new RTCPeerConnection();
  const orders = pc.createDataChannel("orders"); // ordered + reliable
  const market = pc.createDataChannel("market-data", { ordered: false, maxRetransmits: 0 });
  orders.binaryType = "arraybuffer";
  market.binaryType = "arraybuffer";

  let cb: (env: Envelope) => void = () => {};
  orders.onmessage = (ev) => cb(decode(new Uint8Array(ev.data as ArrayBuffer)));
  market.onmessage = (ev) => cb(decode(new Uint8Array(ev.data as ArrayBuffer)));

  pc.onicecandidate = (e) => {
    if (e.candidate) ws.send(JSON.stringify({ type: "candidate", candidate: e.candidate.toJSON() }));
  };
  ws.onmessage = async (ev) => {
    const m = JSON.parse(ev.data as string);
    if (m.type === "answer") await pc.setRemoteDescription({ type: "answer", sdp: m.sdp });
    else if (m.type === "candidate" && m.candidate) await pc.addIceCandidate(m.candidate);
  };

  const offer = await pc.createOffer();
  await pc.setLocalDescription(offer);
  ws.send(JSON.stringify({ type: "offer", sdp: offer.sdp }));

  await Promise.all([waitOpen(orders), waitOpen(market)]);

  return {
    kind: "webrtc",
    sendStream: (env) => orders.send(encode({ ...env, channel: Channel.STREAM })),
    sendDatagram: (env) => market.send(encode({ ...env, channel: Channel.DATAGRAM })),
    onMessage: (fn) => (cb = fn),
    close: () => pc.close(),
  };
}

function waitOpen(dc: RTCDataChannel): Promise<void> {
  return new Promise((res) => {
    if (dc.readyState === "open") res();
    else dc.onopen = () => res();
  });
}

export async function connect(transport: string, host: string): Promise<BrowserConn> {
  switch (transport) {
    case "websocket":
      return connectWebSocket(host);
    case "webtransport":
      return connectWebTransport(host);
    case "webrtc":
      return connectWebRTC(host);
    default:
      throw new Error(`unknown transport ${transport}`);
  }
}

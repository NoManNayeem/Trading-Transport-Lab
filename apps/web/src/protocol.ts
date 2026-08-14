// Shared protocol helpers for the browser client. Uses the SAME generated
// Protobuf schema as the Go gateway (packages/protocol) so all transports
// exchange identical messages (PRD §7, §32).
import { create, toBinary, fromBinary, type MessageInitShape } from "@bufbuild/protobuf";
import { EnvelopeSchema, MessageType, Channel, type Envelope } from "./gen/ttl/v1/ttl_pb";

export { MessageType, Channel };
export type { Envelope };

// EnvelopeInit is the partial init shape accepted by create() (no $typeName).
export type EnvelopeInit = MessageInitShape<typeof EnvelopeSchema>;

export function encode(env: EnvelopeInit): Uint8Array<ArrayBuffer> {
  // Copy into a fresh ArrayBuffer-backed array so it satisfies the DOM
  // send/write typings (which require Uint8Array<ArrayBuffer>).
  return new Uint8Array(toBinary(EnvelopeSchema, create(EnvelopeSchema, env)));
}

export function decode(bytes: Uint8Array): Envelope {
  return fromBinary(EnvelopeSchema, bytes);
}

// nowNs returns a monotonic timestamp in nanoseconds from performance.now().
// Resolution is 100µs by default, 5µs when cross-origin isolated (COOP/COEP).
export function nowNs(): bigint {
  return BigInt(Math.round(performance.now() * 1e6));
}

export interface TransportSupport {
  websocket: boolean;
  webrtc: boolean;
  webtransport: boolean;
  crossOriginIsolated: boolean;
}

// detectSupport feature-detects each transport. The benchmark must never
// silently substitute one transport for another (PRD §10).
export function detectSupport(): TransportSupport {
  return {
    websocket: "WebSocket" in window,
    webrtc: "RTCPeerConnection" in window,
    webtransport: "WebTransport" in window,
    crossOriginIsolated: (globalThis as { crossOriginIsolated?: boolean }).crossOriginIsolated === true,
  };
}

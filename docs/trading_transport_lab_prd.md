# PRD — Real-Time Trading Transport Benchmark

**Project name:** Trading Transport Lab  
**Version:** 1.0  
**Status:** MVP specification  
**Primary goal:** Compare WebSocket/TCP, WebRTC, and WebTransport/QUIC under identical simulated trading workloads and network conditions.

---

## 1. Executive Summary

Trading Transport Lab is a reproducible benchmarking platform for evaluating three browser-accessible real-time communication approaches:

1. **WebSocket over TCP**
2. **WebRTC DataChannel over UDP-based transport**
3. **WebTransport over HTTP/3/QUIC**

All three transports receive the same generated trading workload:

- Market-data updates
- Orders
- Execution reports
- Position/risk updates
- Heartbeats/control messages

The system applies controlled network conditions and measures:

- End-to-end latency
- p50/p95/p99/p99.9 latency
- Jitter
- Throughput
- Message loss
- Reordering
- Recovery time
- CPU and memory usage
- Connection establishment time
- Behavior under network changes

The product is an **experimental/research platform**, not a production trading system and not a claim that QUIC is inherently superior for high-frequency trading.

---

# 2. Problem Statement

Modern browser-based trading applications commonly use WebSocket for real-time updates. WebRTC can provide UDP-based real-time communication, while WebTransport exposes QUIC streams and datagrams to web applications.

There is no simple answer to which transport is best for a given trading workload.

The project will answer questions such as:

- How does packet loss affect each transport?
- How does TCP head-of-line blocking affect mixed trading traffic?
- How do QUIC streams behave when unrelated traffic experiences loss?
- How useful are WebTransport datagrams for market-data-like traffic?
- How does WebRTC DataChannel behave compared with QUIC?
- How does latency distribution change under congestion?
- What happens when the network path changes?
- What are the CPU and memory costs of each approach?

---

# 3. Goals

## Primary goals

- Implement the same trading application over all three transports.
- Generate deterministic and repeatable workloads.
- Apply controlled network impairment.
- Collect transport-independent application metrics.
- Produce side-by-side benchmark reports.
- Visualize latency distributions and throughput.
- Preserve raw experiment data for later analysis.

## Secondary goals

- Support configurable message rates.
- Support configurable message sizes.
- Support reliable and loss-tolerant message classes.
- Support multiple concurrent clients.
- Support automated benchmark runs.
- Export CSV/JSON results.

## Non-goals

The MVP will NOT:

- Connect to real exchanges.
- Place real orders.
- Handle real money.
- Claim suitability for HFT production.
- Implement a complete FIX engine.
- Implement a production-grade market-data feed.
- Optimize for nanosecond-level latency.
- Replace WebRTC media functionality.

---

# 4. Core Architecture

```text
                         Trading Simulator
                                |
                 +--------------+--------------+
                 |              |              |
                 v              v              v
             WebSocket       WebRTC       WebTransport
                 |              |              |
                 v              v              v
                TCP         UDP-based       QUIC
                 |              |              |
                 +--------------+--------------+
                                |
                         Same workload
                                |
                         Metrics Collector
                                |
                    +-----------+-----------+
                    |                       |
                    v                       v
               Time-series data        Raw experiment data
                    |                       |
                    +-----------+-----------+
                                |
                           Dashboard
```

Recommended MVP deployment:

```text
Browser
  |
  +---- WebSocket ----> Gateway
  |
  +---- WebRTC -------> Gateway
  |
  +---- WebTransport -> Gateway
                           |
                     Workload Engine
                           |
                     Metrics Engine
                           |
                       PostgreSQL
```

For network impairment, use a Linux test host or Linux network namespace:

```text
Client namespace
      |
      | veth
      v
Network emulator
      |
      | netem
      v
Server namespace
```

---

# 5. Recommended Technology Stack

## Frontend

- React
- TypeScript
- Vite
- WebTransport browser API
- WebSocket browser API
- WebRTC DataChannel API
- Recharts or Apache ECharts
- Web Workers for high-rate message processing

## Backend

Recommended:

- Rust
- Tokio
- Axum
- Quinn for native QUIC where needed
- WebTransport/HTTP/3 server implementation compatible with browser clients
- WebRTC server implementation for the WebRTC path

Alternative:

- Go
- quic-go
- Pion WebRTC

For the first implementation, **Go + Pion + quic-go** can reduce the amount of low-level Rust work. Rust + Quinn is preferable if protocol internals are a major research objective.

## Storage

MVP:

- PostgreSQL
- JSON/CSV experiment artifacts

Optional later:

- Prometheus
- Grafana
- ClickHouse for very large experiment datasets

## Network simulation

Linux:

- `tc`
- `netem`
- network namespaces
- `iproute2`

Optional:

- `iperf3`
- `tcpdump`
- Wireshark

## Observability

- Prometheus
- Grafana
- OpenTelemetry
- structured JSON logs
- QUIC qlog where supported

---

# 6. Repository Structure

Recommended monorepo:

```text
trading-transport-lab/
├── apps/
│   ├── web/
│   └── dashboard/
│
├── services/
│   ├── gateway/
│   ├── workload/
│   ├── metrics/
│   └── signaling/
│
├── transports/
│   ├── websocket/
│   ├── webrtc/
│   └── webtransport/
│
├── packages/
│   ├── protocol/
│   ├── workload-schema/
│   └── metrics-schema/
│
├── experiments/
│   ├── baseline/
│   ├── packet-loss/
│   ├── latency/
│   ├── congestion/
│   └── migration/
│
├── infra/
│   ├── docker/
│   ├── compose/
│   └── netem/
│
├── scripts/
│   ├── setup.sh
│   ├── run-experiment.sh
│   └── collect-results.sh
│
├── data/
│   ├── raw/
│   └── processed/
│
├── docs/
│
├── Cargo.toml
├── package.json
├── docker-compose.yml
└── README.md
```

---

# 7. Standard Application Protocol

Do not benchmark different application semantics.

All transports should exchange the same logical messages.

Use a compact binary encoding for serious benchmarks.

Recommended:

- Protobuf for initial development
- FlatBuffers or custom binary encoding later if serialization overhead becomes significant

Message envelope:

```text
Message {
    experiment_id
    connection_id
    sequence_number
    timestamp_ns
    message_type
    payload_size
    payload
}
```

Message types:

```text
MARKET_DATA
NEW_ORDER
CANCEL_ORDER
ORDER_ACK
EXECUTION_REPORT
POSITION_UPDATE
RISK_UPDATE
HEARTBEAT
CONTROL
```

---

# 8. Message Semantics

## Reliable messages

These must arrive correctly and in order:

- New order
- Cancel order
- Order acknowledgement
- Execution report
- Position update
- Risk update
- Session/control messages

## Loss-tolerant messages

These may be modeled as replaceable/latest-value data:

- Selected market-data updates
- Telemetry
- UI metrics

Do not assume that all market data should be unreliable. The benchmark must explicitly define whether a market-data experiment uses reliable or loss-tolerant semantics.

---

# 9. Transport Implementations

## 9.1 WebSocket

Architecture:

```text
Browser
   |
WebSocket
   |
TCP
   |
Gateway
```

Use:

```typescript
const ws = new WebSocket(url);
ws.binaryType = "arraybuffer";
```

The server must expose the same application protocol and workload as the other transports.

Important experiment:

- Put orders and market data on the same WebSocket.
- Introduce packet loss.
- Measure whether application-level delivery is delayed by TCP retransmission.

---

# 9.2 WebRTC

Architecture:

```text
Browser
   |
WebRTC DataChannel
   |
UDP-based transport
   |
Gateway
```

Use two DataChannels for an initial experiment:

```text
orders-channel
market-data-channel
```

Configure:

```text
orders:
  ordered = true
  reliable = true

market-data:
  ordered = false
  maxRetransmits = 0
```

Do not compare WebRTC and QUIC as if their protocols were identical. WebRTC includes additional machinery such as ICE, DTLS, SCTP/DataChannels, NAT traversal, and connection management.

WebRTC signaling can use WebSocket/HTTP; signaling traffic is not part of the media/data transport benchmark.

---

# 9.3 WebTransport

Architecture:

```text
Browser
   |
WebTransport
   |
HTTP/3
   |
QUIC
   |
Gateway
```

Use:

- Bidirectional streams for reliable ordered traffic.
- QUIC/WebTransport datagrams for loss-tolerant traffic.

Conceptual mapping:

```text
QUIC Connection
|
+-- Stream: orders
+-- Stream: executions
+-- Stream: risk
|
+-- Datagram: selected market updates
```

The application must record whether a message was sent through a stream or datagram.

---

# 10. Browser Compatibility

The browser application should feature-detect each transport.

Example:

```typescript
const supportsWebTransport = "WebTransport" in window;
const supportsWebRTC = "RTCPeerConnection" in window;
const supportsWebSocket = "WebSocket" in window;
```

The benchmark must record:

```text
browser
browser_version
OS
transport
transport_configuration
```

Do not silently substitute one transport for another.

If WebTransport is unavailable, mark the test as unavailable.

---

# 11. Trading Workload Generator

The workload generator is one of the most important components.

A workload profile:

```yaml
name: normal-market
duration_seconds: 60

market_data:
  rate_per_second: 50000
  message_size_bytes: 256

orders:
  rate_per_second: 1000
  message_size_bytes: 192

executions:
  rate_per_second: 1000
  message_size_bytes: 220

risk:
  rate_per_second: 100
  message_size_bytes: 128
```

Example high-burst profile:

```yaml
name: market-open

market_data:
  rate_per_second: 500000
  message_size_bytes: 512

orders:
  rate_per_second: 5000

executions:
  rate_per_second: 5000
```

---

# 12. Deterministic Workloads

Every generated message should have:

```text
sequence_number
send_timestamp
message_type
experiment_id
```

Use a deterministic seed:

```yaml
random_seed: 12345
```

This makes experiments repeatable.

---

# 13. Metrics

Every message should allow calculation of:

```text
send_timestamp
receive_timestamp
latency = receive_timestamp - send_timestamp
```

Collect:

## Latency

- min
- max
- mean
- p50
- p90
- p95
- p99
- p99.9

## Throughput

- messages/sec
- bytes/sec
- goodput

## Reliability

- sent
- received
- missing
- duplicate
- reordered

## Transport

- connection establishment time
- connection duration
- stream count
- datagram count
- retransmission information where available

## System

- CPU
- memory
- network bandwidth
- browser CPU
- server CPU

---

# 14. Clock Synchronization

For a single-machine benchmark, use:

```text
performance.now()
```

or an equivalent monotonic clock.

For distributed machines, do NOT blindly subtract wall-clock timestamps.

Use:

- synchronized NTP/PTP where appropriate
- RTT-based measurement
- server-side timestamps
- client-side monotonic measurements

Record whether clocks are synchronized.

For an initial MVP, run client and server on the same physical host using network namespaces.

---

# 15. Experiment Matrix

Every benchmark should define:

```yaml
transport: websocket
workload: market-open

network:
  latency_ms: 50
  jitter_ms: 5
  loss_percent: 1
  bandwidth_mbps: 100

duration_seconds: 60
```

Run the same configuration for all transports.

---

# 16. Required Experiments

## Experiment A — Baseline

```text
RTT: 0–1 ms
Loss: 0%
Jitter: 0
Bandwidth: unlimited
```

Purpose:

Measure pure application/transport overhead.

---

## Experiment B — WAN latency

Run:

```text
10 ms
25 ms
50 ms
100 ms
200 ms
```

Purpose:

Study latency sensitivity.

---

## Experiment C — Packet loss

Run:

```text
0%
0.1%
0.5%
1%
2%
5%
10%
```

Purpose:

Study recovery behavior.

---

## Experiment D — Jitter

Run:

```text
0 ms
5 ms
10 ms
25 ms
50 ms
```

Purpose:

Study tail latency and jitter.

---

## Experiment E — Bandwidth constraints

Run:

```text
1 Mbps
5 Mbps
10 Mbps
50 Mbps
100 Mbps
```

Purpose:

Study congestion and queueing.

---

## Experiment F — Burst traffic

Simulate:

```text
Normal:
50K msg/s

Burst:
500K msg/s for 2 seconds
```

Measure:

- latency spike
- packet loss
- recovery time
- queue buildup

---

## Experiment G — Mixed traffic

Send simultaneously:

```text
500K market updates/sec
5K orders/sec
5K executions/sec
1K risk updates/sec
```

Purpose:

Study whether one traffic class interferes with another.

This is one of the most important experiments.

---

## Experiment H — Network path change

Where supported by the environment, change the client network/path.

Measure:

```text
connection interruption
application-visible errors
reconnection time
messages lost
```

Do not assume that WebRTC and QUIC expose identical migration behavior.

---

# 17. TCP Head-of-Line Experiment

This is a key demonstration.

Send:

```text
Stream/logical channel A:
large market-data payload

Stream/logical channel B:
small order message
```

Introduce loss into A.

Measure whether B is delayed.

For WebSocket/TCP:

```text
TCP byte stream
       |
       X packet loss
       |
       +---- order delivery delayed
```

For QUIC:

```text
QUIC
+---- Stream A ---- loss
|
+---- Stream B ---- continues
```

This only applies when the application actually maps B to an independent QUIC stream. If everything is placed into one stream, stream-level ordering still applies.

---

# 18. WebTransport Datagram Experiment

Compare:

```text
Market data via:
1. reliable stream
2. unreliable datagram
```

Under:

```text
1% loss
5% loss
10% loss
```

Measure:

- freshness
- delivery rate
- latency
- recovery
- application usefulness

Define a market-data policy such as:

```text
If update N is stale when N+1 arrives:
discard N.
```

This models a latest-value workload rather than blindly treating loss as acceptable.

---

# 19. Dashboard

Required screens:

## Overview

```text
Transport       p50     p99     Throughput
-------------------------------------------
WebSocket       3.2ms   18ms    98K msg/s
WebRTC          2.8ms   12ms    101K msg/s
WebTransport    2.4ms   10ms    104K msg/s
```

## Latency chart

Plot latency over time.

## Percentile chart

Compare:

```text
p50
p95
p99
p99.9
```

## Throughput chart

Messages/sec over time.

## Loss/recovery

Show missing/recovered messages.

## Transport health

Show:

```text
connection state
RTT
streams
datagrams
bytes sent
bytes received
```

---

# 20. Experiment Storage

Each experiment gets a unique ID:

```text
EXP-2026-000001
```

Metadata:

```json
{
  "experiment_id": "EXP-2026-000001",
  "transport": "webtransport",
  "browser": "Chrome",
  "workload": "market-open",
  "duration_seconds": 60,
  "network": {
    "latency_ms": 50,
    "loss_percent": 1,
    "jitter_ms": 5
  }
}
```

Store raw measurements separately from aggregated results.

Recommended:

```text
data/raw/EXP-2026-000001.jsonl
data/processed/EXP-2026-000001.json
```

---

# 21. Linux Network Test Environment

For reproducible experiments, use Linux.

Install:

```bash
sudo apt update

sudo apt install -y \
  iproute2 \
  iperf3 \
  tcpdump \
  wireshark \
  jq \
  curl \
  git \
  build-essential
```

Verify:

```bash
tc -V
ip -V
iperf3 --version
```

---

# 22. Basic netem Commands

Add 50 ms delay:

```bash
sudo tc qdisc add dev eth0 root netem delay 50ms
```

Add jitter:

```bash
sudo tc qdisc change dev eth0 root netem delay 50ms 10ms
```

Add 1% packet loss:

```bash
sudo tc qdisc change dev eth0 root netem delay 50ms 10ms loss 1%
```

Add bandwidth:

```bash
sudo tc qdisc change dev eth0 root netem \
  delay 50ms 10ms loss 1%
```

For proper bandwidth shaping, combine netem with `tbf` or use a dedicated namespace/topology.

Remove:

```bash
sudo tc qdisc del dev eth0 root
```

**Do not run these commands on a production server or primary network interface. Use a dedicated lab VM, namespace, or disposable test machine.**

---

# 23. Recommended Network Namespace Setup

Create:

```text
ns-client
    |
   veth
    |
ns-router
    |
   veth
    |
ns-server
```

Commands:

```bash
sudo ip netns add client
sudo ip netns add router
sudo ip netns add server
```

Create veth pairs:

```bash
sudo ip link add veth-c type veth peer name veth-cr
sudo ip link add veth-s type veth peer name veth-sr
```

Move interfaces:

```bash
sudo ip link set veth-c netns client
sudo ip link set veth-cr netns router

sudo ip link set veth-s netns server
sudo ip link set veth-sr netns router
```

Then assign addresses and enable routing.

The final topology:

```text
client namespace
10.10.1.2
     |
10.10.1.1
router
10.10.2.1
     |
10.10.2.2
server namespace
```

Apply `tc netem` to the router-side interfaces.

This avoids damaging the host network.

---

# 24. Docker Development Environment

Services:

```text
web
gateway
workload
postgres
prometheus
grafana
```

Start:

```bash
docker compose up --build
```

Stop:

```bash
docker compose down
```

Remove volumes:

```bash
docker compose down -v
```

Logs:

```bash
docker compose logs -f gateway
```

---

# 25. CLI

The project should expose one CLI:

```bash
ttl
```

Commands:

```bash
ttl transports
ttl workloads
ttl network
ttl experiment
ttl results
ttl report
```

Examples:

```bash
ttl transports list
```

```bash
ttl workloads list
```

```bash
ttl network apply \
  --latency 50ms \
  --jitter 10ms \
  --loss 1%
```

Run:

```bash
ttl experiment run \
  --transport websocket \
  --workload market-open \
  --duration 60
```

Then:

```bash
ttl experiment run \
  --transport webrtc \
  --workload market-open \
  --duration 60
```

And:

```bash
ttl experiment run \
  --transport webtransport \
  --workload market-open \
  --duration 60
```

Compare:

```bash
ttl results compare \
  EXP-2026-000001 \
  EXP-2026-000002 \
  EXP-2026-000003
```

Generate report:

```bash
ttl report generate \
  --experiments EXP-2026-000001,EXP-2026-000002,EXP-2026-000003 \
  --output report.html
```

---

# 26. Suggested API

REST endpoints:

```text
GET  /api/transports
GET  /api/workloads
POST /api/experiments
GET  /api/experiments/:id
GET  /api/experiments/:id/results
POST /api/experiments/:id/stop
GET  /api/experiments/:id/metrics
```

WebSocket/WebTransport/WebRTC endpoints are separate transport endpoints.

Example:

```text
/ws
/webrtc
/webtransport
```

---

# 27. Control Plane vs Data Plane

Keep these separate.

## Control plane

Use HTTP/REST:

```text
Create experiment
Start experiment
Stop experiment
Configure workload
Configure network
Fetch results
```

## Data plane

Use the transport being tested:

```text
WebSocket
WebRTC
WebTransport
```

Do NOT send benchmark traffic through the control plane.

---

# 28. Security

For development:

- TLS everywhere where required.
- Use generated local certificates.
- Never use production credentials.
- Never connect to real trading venues.
- Never allow arbitrary public users to generate unlimited traffic.

WebTransport/HTTP/3 requires HTTPS in browser contexts.

For local development, create a trusted development certificate using `mkcert`.

Install:

```bash
sudo apt install mkcert
```

Then:

```bash
mkcert -install
mkcert localhost 127.0.0.1 ::1
```

---

# 29. Development Certificate

Store only development certificates:

```text
infra/certs/
  localhost.pem
  localhost-key.pem
```

Add to `.gitignore`:

```gitignore
infra/certs/*.pem
```

Never commit private keys.

---

# 30. Development Environment

Recommended:

```text
OS:
Ubuntu 24.04 LTS

Node:
22+

Rust:
stable

Go:
1.24+

Python:
3.12+

Docker:
latest stable

Browser:
Recent Chrome/Chromium
```

Record actual versions in every experiment.

---

# 31. Local Development Commands

Frontend:

```bash
cd apps/web
npm install
npm run dev
```

Backend:

```bash
cargo run --release
```

or, for Go:

```bash
go run ./services/gateway
```

Build:

```bash
npm run build
cargo build --release
```

Tests:

```bash
npm test
cargo test
```

---

# 32. Benchmark Rules

Every transport must:

1. Receive the same workload.
2. Use the same message encoding.
3. Use the same message sizes.
4. Run for the same duration.
5. Run under identical network conditions.
6. Use the same client machine.
7. Use the same server machine.
8. Record software/browser versions.
9. Run multiple repetitions.
10. Report confidence intervals or variation.

Never compare a 10-minute WebSocket test with a 30-second QUIC test.

---

# 33. Repetitions

Minimum:

```text
10 repetitions per configuration
```

For important experiments:

```text
30 repetitions
```

Report:

```text
median
p95
confidence interval
standard deviation where appropriate
```

Do not rely on one benchmark run.

---

# 34. Avoiding Benchmark Contamination

Do not:

- run heavy background processes
- run unrelated downloads
- benchmark through a VPN unless the VPN is part of the experiment
- compare different message encoders
- mix browser tabs generating traffic
- use different CPU limits
- change browser versions between transports

Record:

```text
CPU model
RAM
OS
browser
browser version
server version
network topology
```

---

# 35. Success Criteria

MVP is successful when:

- All three transports can connect from the browser.
- All three receive identical workloads.
- The same logical message schema is used.
- Experiments can apply latency/loss/jitter.
- Latency percentiles are recorded.
- Throughput is recorded.
- Packet/message loss is recorded.
- Results can be compared.
- Raw data can be exported.
- Experiments are repeatable.
- Dashboard displays meaningful differences.

---

# 36. Phase Plan

## Phase 1 — Transport skeleton

Implement:

```text
WebSocket
WebRTC
WebTransport
```

with:

```text
PING
MARKET_DATA
ORDER
```

Goal:

Verify all transports work.

---

## Phase 2 — Workload engine

Add:

```text
market data
orders
executions
risk
```

Add deterministic seeds.

---

## Phase 3 — Metrics

Add:

```text
p50
p95
p99
p99.9
throughput
loss
jitter
```

---

## Phase 4 — Network emulator

Implement:

```text
latency
jitter
loss
bandwidth
burst
```

---

## Phase 5 — Dashboard

Build:

```text
live metrics
latency graph
throughput graph
comparison
experiment history
```

---

## Phase 6 — QUIC-specific experiments

Implement:

```text
multiple streams
datagrams
mixed reliable/unreliable traffic
network-path change
connection recovery
```

---

## Phase 7 — Scale testing

Test:

```text
1 client
10 clients
100 clients
1,000 clients
```

Measure:

```text
CPU
RAM
connections
throughput
latency
```

---

# 37. Example First Experiment

Profile:

```yaml
name: baseline-50ms

duration_seconds: 60
random_seed: 42

workload:
  market_data:
    rate_per_second: 50000
    size_bytes: 256

  orders:
    rate_per_second: 1000
    size_bytes: 192

  executions:
    rate_per_second: 1000
    size_bytes: 220

network:
  latency_ms: 50
  jitter_ms: 5
  loss_percent: 1
  bandwidth_mbps: 100
```

Run:

```bash
ttl experiment run \
  --transport websocket \
  --profile baseline-50ms
```

Then:

```bash
ttl experiment run \
  --transport webrtc \
  --profile baseline-50ms
```

Then:

```bash
ttl experiment run \
  --transport webtransport \
  --profile baseline-50ms
```

Compare:

```bash
ttl results compare --latest 3
```

---

# 38. Expected Research Questions

The project should explicitly investigate:

### Q1

Does QUIC reduce tail latency compared with WebSocket/TCP under packet loss?

### Q2

Does QUIC stream multiplexing reduce cross-traffic interference?

### Q3

Do QUIC datagrams provide useful latency/freshness characteristics for loss-tolerant market data?

### Q4

How does WebRTC DataChannel compare with QUIC under loss and jitter?

### Q5

What is the CPU cost of each transport?

### Q6

How does performance scale with concurrent clients?

### Q7

How does network migration affect active sessions?

### Q8

Under what network conditions does each transport perform best?

These questions are more valuable than simply asking "which one is fastest?"

---

# 39. Important Interpretation Rule

Do not conclude:

> QUIC is better because its average latency was lower.

Instead analyze:

```text
p50
p95
p99
p99.9
```

A trading system often cares more about **tail behavior and jitter** than a simple average.

A useful result might be:

```text
                 p50      p99      p99.9
WebSocket        2.0ms    9ms       31ms
WebRTC           1.8ms    8ms       25ms
WebTransport     2.1ms    6ms       12ms
```

That would suggest a potentially interesting tail-latency advantage even if QUIC does not win p50.

These are example numbers only, not expected results.

---

# 40. Future Extensions

After the MVP:

- FIX message encoding
- FIXP experiments
- multi-region gateways
- market-data snapshots
- order-book replication
- exchange simulator
- Kafka/NATS integration
- Redis market state
- ClickHouse analytics
- Prometheus/Grafana
- qlog visualization
- packet capture correlation
- 10K+ concurrent clients
- Kubernetes deployment
- cloud-region experiments
- Wi-Fi/4G/5G mobility experiments

---

# 41. Recommended Final Architecture

```text
                         ┌─────────────────────┐
                         │   Trading Browser   │
                         │                     │
                         │  Order Book         │
                         │  Orders             │
                         │  Executions         │
                         │  Positions          │
                         │  Risk               │
                         └──────────┬──────────┘
                                    │
             ┌──────────────────────┼──────────────────────┐
             │                      │                      │
             ▼                      ▼                      ▼
        WebSocket                WebRTC              WebTransport
             │                      │                      │
             ▼                      ▼                      ▼
            TCP                  UDP-based                QUIC
             │                      │                      │
             └──────────────────────┼──────────────────────┘
                                    │
                              Gateway Cluster
                                    │
                       ┌────────────┼────────────┐
                       │            │            │
                       ▼            ▼            ▼
                  Workload      Metrics      Experiment
                   Engine        Engine        Engine
                       │            │            │
                       └────────────┼────────────┘
                                    │
                             PostgreSQL
                                    │
                             Dashboard/API
```

---

# 42. Final Recommendation

Build the MVP around **one simulated trading terminal and one gateway**, not a complete exchange.

The first milestone should be:

```text
Browser
  |
  +-- WebSocket
  |
  +-- WebRTC
  |
  +-- WebTransport
        |
        v
Same 50K msg/sec market-data workload
        |
        v
Same metrics
        |
        v
Side-by-side benchmark
```

Once that works, introduce packet loss, latency, jitter, bursts, independent QUIC streams, and datagrams.

The core deliverable is not the trading UI. It is the **reproducible experimental framework that can answer where WebSocket, WebRTC, and WebTransport/QUIC differ under realistic real-time trading workloads.**

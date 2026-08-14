# Trading Transport Lab

A **reproducible benchmarking platform** that runs the *same* simulated trading
workload over **WebSocket/TCP**, **WebRTC DataChannel**, and
**WebTransport/HTTP-3/QUIC** under identical, controlled network conditions —
then compares end-to-end latency (p50…p99.9), jitter, throughput, loss,
reordering, and recovery.

The goal is to answer **where** the transports differ (tail latency, TCP
head-of-line blocking, cross-traffic interference, loss recovery) — not merely
"which is fastest" (PRD §38–39).

> ⚠️ Research/experimental platform. **Not** a production trading system; it
> connects to no real venue, places no real orders, and makes no claim that QUIC
> is inherently superior for HFT (PRD §3 non-goals).

---

## Screenshots

<p align="center">
  <img src="screenshots/benchmark.png" alt="Benchmark page — feature detection + RTT/workload" width="80%">
</p>
<p align="center">
  <img src="screenshots/dashboard.png" alt="Live dashboard — streaming per-class throughput" width="49%">
  <img src="screenshots/terminal.png" alt="Trading terminal — synthetic market/orders view" width="49%">
</p>
<p align="center">
  <img src="screenshots/report.png" alt="Generated HTML benchmark report" width="80%">
</p>

> Capture these into [`screenshots/`](screenshots/README.md) — the tags above render them responsively on GitHub.

---

## Table of contents

- [Architecture](#architecture)
- [How a run works](#how-a-run-works)
- [Tech stack](#tech-stack)
- [Quick start](#quick-start)
- [The `ttl` CLI](#the-ttl-cli)
- [Frontend](#frontend)
- [Experiment matrix](#experiment-matrix)
- [Metrics & clock methodology](#metrics--clock-methodology)
- [Result storage](#result-storage)
- [Network impairment](#network-impairment)
- [Repository layout](#repository-layout)
- [Status](#status)
- [Tests](#tests)

---

## Architecture

```mermaid
flowchart TB
    subgraph Browser["Browser client (React + Vite)"]
        UI["Benchmark · Live dashboard · Trading terminal"]
    end
    subgraph Headless["Headless load client (Go)"]
        LG["ttl / loadgen — high-rate, true one-way latency"]
    end

    subgraph Gateway["Gateway (Go) — data plane"]
        WS["/ws — WebSocket/TCP"]
        RTC["/webrtc-signal + DataChannels"]
        WT["/webtransport — HTTP-3/QUIC"]
        WL["Workload generator (deterministic, seeded)"]
    end

    UI -->|"same Protobuf Envelope"| WS & RTC & WT
    LG -->|"same Protobuf Envelope"| WS & RTC & WT
    WS & RTC & WT --> WL

    LG --> MET["Metrics engine — HDR percentiles, loss/reorder/dup"]
    MET --> ART["data/raw/*.jsonl + data/processed/*.json"]
    MET --> DB[("SQLite — data/ttl.db")]
    ART --> RPT["ttl report → report.html"]
    DB --> CMP["ttl results list / compare"]

    NET["netem / tc (Linux, privileged Docker)"] -.->|"latency · jitter · loss · bandwidth"| Gateway
```

Every transport carries **one identical Protobuf `Envelope`** — the only variable
under test is *which* transport (and stream vs datagram) carries it (PRD §7, §32).
The control plane (experiment lifecycle) is kept separate from the data plane;
benchmark traffic never rides the control channel (PRD §27).

## How a run works

```mermaid
sequenceDiagram
    participant C as Client (ttl / browser)
    participant G as Gateway
    participant M as Metrics
    C->>G: CONTROL {experiment_id, profile} (START)
    Note over G: Load profile, seed deterministic generator
    loop for the profile duration
        G-->>C: MARKET_DATA / ORDER / EXEC / RISK (t_send_ns stamped)
    end
    C->>M: per message: latency = recv_mono − t_send_ns
    G->>C: CONTROL {sent counts} (DONE)
    C->>M: Finalize → HDR percentiles, loss, throughput
    M->>M: write raw JSONL + processed JSON + SQLite row
```

The gateway **generates the workload server→client** (matching market-data
semantics), so the client measures latency directly. Because the headless Go
client and gateway share the host monotonic clock, this is **true one-way
latency**; the browser can't share that clock, so it reports **RTT/2** instead
(see [methodology](#metrics--clock-methodology)).

## Tech stack

| Layer | Choice | Version (Aug 2026) |
|---|---|---|
| WebRTC (server) | Pion | `github.com/pion/webrtc/v4` 4.2.x |
| QUIC / HTTP-3 | quic-go | 0.61 |
| WebTransport | quic-go/webtransport-go (draft-16, matches Chrome) | 0.12 |
| WebSocket | coder/websocket (binary-first) | 1.8.x |
| Serialization | Protobuf — Go opaque API + protobuf-es v2 (TS), via `buf` | 1.36 / 2.x |
| Percentiles | HdrHistogram (Go) | 1.3 |
| Result store | SQLite (pure-Go `modernc.org/sqlite`) + JSON/JSONL artifacts | 1.56 |
| Frontend | React + Vite + TypeScript, **uPlot** streaming charts | 19 / 7 / 5.9 |
| CLI | Cobra | 1.10 |
| Impairment | Linux `tc` / `netem` / `tbf` + network namespaces | — |
| Dev env | Docker Compose (gateway privileged w/ NET_ADMIN), Postgres, Prometheus, Grafana | — |

## Quick start

### One command (Docker) — recommended

```bash
bash scripts/gen-certs.sh          # ECDSA P-256 dev cert for WebTransport (host-side, mounted in)
docker compose up --build          # gateway + web + postgres + prometheus + grafana
```

- **Browser client:** http://localhost:5173 (Chrome/Edge)
- Gateway: WS/signaling `:8080`, WebTransport `:8443/udp` · Grafana `:3000` · Prometheus `:9090`

Run a benchmark and view results:

```bash
docker exec -it ttl-gateway ttl experiment run --transport all --profile smoke --repetitions 5
docker exec -it ttl-gateway ttl results list
docker exec -it ttl-gateway ttl report generate --latest 15 --output /app/data/report.html
```

### Local binaries (no Docker)

```bash
bash scripts/setup.sh              # certs + protobuf codegen + build bin/ + npm install
./bin/gateway &                    # WS :8080, WebRTC-signal :8080, WebTransport :8443
./bin/ttl experiment run --transport all --profile smoke --experiment EXP-DEMO --repetitions 5
./bin/ttl results compare --latest 3
./bin/ttl report generate --latest 3 --output report.html
```

Browser client without Docker (run from the **repo root**, not `apps/web`):

```bash
npm run dev -w apps/web            # http://localhost:5173 (COOP/COEP on for the 5µs clock)
```

## The `ttl` CLI

```text
ttl transports list                      # websocket | webrtc | webtransport
ttl workloads list                       # profiles in experiments/
ttl experiment run   --transport all --profile smoke --repetitions 10
ttl experiment matrix --file experiments/matrix/C-packet-loss.yaml --iface eth0
ttl results list     [--limit 20]        # recent runs from SQLite
ttl results compare  [ids... | --latest 3]
ttl report generate  --latest 9 --output report.html
ttl network apply    --iface eth0 --latency 50ms --jitter 10ms --loss 1% --bandwidth 100mbit
ttl network clear    --iface eth0
```

## Frontend

Three pages (tabbed):

- **Benchmark** — feature-detects each transport (no silent substitution, PRD §10),
  runs an RTT probe (one-way ≈ RTT/2) and a workload-receive counter per transport.
- **Live dashboard** — streams a profile server→client and plots **per-message-class
  throughput** and loss live (uPlot). This is the meaningful "market data + orders +
  executions + risk" view.
- **Trading terminal** — cosmetic panels (ticker, order blotter, positions) driven by
  live message *counts*. Clearly labelled **synthetic** — payloads are deterministic
  random bytes, so there are no real prices.

> uPlot rendering runs on the main thread with interval-batched updates. A
> Web-Worker + OffscreenCanvas split is possible for WS/WebTransport but **not**
> WebRTC (`RTCPeerConnection` is main-thread only) — noted as a future optimization.

## Experiment matrix

Eight A–H definitions in [`experiments/matrix/`](experiments/matrix/) sweep one
variable each (latency, loss, jitter, bandwidth, burst, mixed, migration). See
[docs/experiments.md](docs/experiments.md) for the catalogue and interpretation
rules. Each experiment runs every transport for N repetitions and reports median
+ 95% CI (PRD §33).

## Metrics & clock methodology

```mermaid
flowchart LR
    A["Headless Go client ↔ Go gateway<br/>(same host)"] -->|shared CLOCK_MONOTONIC| B["true one-way latency<br/>clock_sync: true_one_way"]
    C["Browser ↔ gateway"] -->|independent clocks| D["RTT/2 via PING/PONG<br/>clock_sync: rtt_half"]
```

- **Latency** — HDR histogram → min/mean/p50/p90/p95/p99/**p99.9**/max. Tail
  percentiles and jitter matter more than the mean (PRD §39).
- **Reliability** — sent/received/**missing**/duplicate/reordered via sequence
  numbers, per `(message type, channel)`.
- **Throughput** — msg/s, bytes/s, goodput.
- Browser (`rtt_half`) and headless (`true_one_way`) numbers are tagged and
  **never compared directly**.

## Result storage

Every run is written three ways (PRD §20):

- `data/raw/<exp>-<transport>.jsonl` — one line per message (re-analysis).
- `data/processed/<exp>-<transport>.json` — aggregated result.
- **SQLite** `data/ttl.db` — queryable `runs` + `streams` for `ttl results list`.

```mermaid
erDiagram
    runs ||--o{ streams : has
    runs {
        int run_id PK
        string experiment_id
        string transport
        string profile
        string clock_sync
        real duration_sec
        real loss_percent
        int p50_ns
        int p99_ns
        int p999_ns
        string created_at
    }
    streams {
        int run_id FK
        string type
        string channel
        int sent
        int received
        int missing
        int p99_ns
    }
```

## Network impairment

`tc`/`netem` are Linux-only, so run inside the **privileged gateway container**
or a Linux VM. The rigorous path uses network namespaces so impairment never
touches a real interface (PRD §22–23):

```mermaid
flowchart LR
    client["client ns<br/>10.10.1.2"] -- veth --> router["router ns<br/>tc netem + tbf"] -- veth --> server["server ns<br/>10.10.2.2 (gateway)"]
```

```bash
docker exec -it ttl-gateway bash
netns-setup.sh                                  # build the topology
ip netns exec server gateway &
run-matrix.sh experiments/matrix/C-packet-loss.yaml
```

## Repository layout

```text
apps/web            React browser client (Benchmark / Dashboard / Terminal)
services/gateway    Go data-plane server (WS / WebRTC / WebTransport)
services/loadgen    headless load client
services/workload   deterministic seeded generator (+tests)
services/metrics    HDR percentiles, loss/reorder/dup, artifacts (+tests)
services/store      SQLite persistence
internal/{clock,wire,gwtransport,clienttransport,control,runner}
cmd/ttl             CLI (transports/workloads/experiment/results/report/network)
packages/protocol   .proto + generated Go/TS
experiments/        workload profiles + matrix/ (A–H)
infra/{docker,certs,prometheus}  compose, Dockerfiles, dev certs
scripts/            setup · gen-certs · netns-setup · run-matrix · collect-results
```

## Status

| Area | Status |
|---|---|
| Protocol, 3 transports (server+client), end-to-end | ✅ verified |
| Deterministic workload (+tests) | ✅ |
| Metrics: HDR percentiles, loss/reorder/dup, artifacts (+tests) | ✅ |
| SQLite storage + `results list` | ✅ |
| CLI: run / matrix / compare / report / network + repetitions & 95% CI | ✅ |
| HTML report (overview + charts + per-stream detail) | ✅ |
| Browser client: Benchmark + Live dashboard + Trading terminal | ✅ builds |
| A–H matrix, netem/netns, docker-compose (one command) | ✅ |
| **Per-class independent QUIC streams** (TCP HoL demo, §17) | ⏳ single stream today |
| PostgreSQL persistence + REST control plane | ⏳ |
| Grafana/Prometheus dashboards, migration (§H), 1K-client scale | ⏳ |

## Tests

```bash
go test ./...                      # workload determinism + metrics math
go vet ./...
npm run build -w apps/web          # browser client typecheck + build
```

See the [PRD](docs/trading_transport_lab_prd.md) and
[experiment catalogue](docs/experiments.md) for full detail.

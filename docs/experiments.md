# Experiment catalogue & interpretation

All experiments run the **same** deterministic workload over each transport
under **identical** network conditions, for the same duration, with repetitions
(PRD §32-33). Compare distributions — especially **p99 / p99.9 and jitter** —
not averages (PRD §39).

## Matrix (experiments/matrix/*.yaml)

| ID | File | Sweep | Question |
|----|------|-------|----------|
| A | A-baseline | none | Pure application/transport overhead |
| B | B-wan-latency | latency 10–200 ms | Latency sensitivity |
| C | C-packet-loss | loss 0–10 % | Recovery + tail latency (TCP HoL vs QUIC) |
| D | D-jitter | jitter 0–50 ms | Tail latency under jitter |
| E | E-bandwidth | bw 1–100 Mbps | Congestion / queueing |
| F | F-burst | market-open | Latency spike, loss, recovery |
| G | G-mixed | loss 0/1/5 % | Does market-data volume delay orders/exec/risk? |
| H | H-migration | — | Path change: interruption + recovery |

Run one:
```bash
ttl experiment matrix --file experiments/matrix/C-packet-loss.yaml --iface veth-cr
# or the rigorous netns path:
run-matrix.sh experiments/matrix/C-packet-loss.yaml
```

## Flagship experiments

### TCP head-of-line blocking (PRD §17)
Put a large market-data payload on channel A and small orders on channel B;
inject loss into A; measure whether B is delayed.
- **WebSocket/TCP**: one byte stream → loss in A delays B (HoL).
- **QUIC**: only avoids this if A and B map to **independent streams**.
- **Current status**: the WebTransport path uses a *single* bidi stream, so it
  currently exhibits stream-level ordering like TCP. Mapping each message class
  to its own QUIC stream (orders / executions / risk / market-data) is the key
  next step to demonstrate the QUIC advantage. The per-`(type,channel)` metrics
  breakdown already reports each class's tail latency, so once independent
  streams land, the interference difference is directly visible.

### Datagram vs stream for market data (PRD §18)
Set `market_data.reliable: false` in a profile (see `market-open.yaml`) → market
data rides **WebRTC unordered/maxRetransmits=0** and **WebTransport datagrams**,
while orders/exec/risk stay reliable. Under 1/5/10 % loss, compare freshness and
delivery rate of datagram vs stream market data. A latest-value policy (discard
stale update N when N+1 arrives) models a real market-data feed rather than
treating loss as free.

### Mixed traffic (Experiment G — most important)
High-volume market data alongside low-rate orders/executions/risk on one
connection. Inspect the **per-stream** results in `data/processed/*.json`: if the
order/exec/risk streams' p99 rises when market-data volume rises, that transport
lets one traffic class interfere with another.

## Interpretation rules (PRD §39)
- Never conclude "X is better" from p50 alone. Report p50/p95/p99/p99.9.
- Record environment for every run (CPU/RAM/OS/versions/topology — PRD §34).
- Run ≥10 repetitions (30 for important experiments); report median + 95% CI
  (`ttl experiment run --repetitions N` prints these).
- Browser (`rtt_half`) and headless (`true_one_way`) latencies are not
  comparable — each result records which method produced it.

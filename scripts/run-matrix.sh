#!/usr/bin/env bash
# Run an A–H experiment matrix over the netns topology (scripts/netns-setup.sh).
# netem is applied on the router veth (impairing server->client, the measured
# direction), the gateway runs in the server ns, and ttl runs in the client ns.
#
# Usage: run-matrix.sh experiments/matrix/C-packet-loss.yaml
#
# Requires: Linux, root, the topology up, and the gateway already running in the
# server ns. This is the rigorous netns path; `ttl experiment matrix` is the
# simpler same-host variant.
set -euo pipefail

MATRIX="${1:?usage: run-matrix.sh <matrix.yaml>}"
ROUTER_IFACE="${ROUTER_IFACE:-veth-cr}"   # server->client egress
SERVER_IP="${SERVER_IP:-10.10.2.2}"

# Parse the matrix YAML with python3 (available on the lab host).
read -r WORKLOAD PARAM VALUES REPS TRANSPORTS < <(python3 - "$MATRIX" <<'PY'
import sys, yaml
s = yaml.safe_load(open(sys.argv[1]))
print(s["workload"], s["sweep"]["param"],
      ",".join(str(v) for v in s["sweep"]["values"]),
      s.get("repetitions", 10),
      ",".join(s["transports"]))
PY
)

echo "matrix=$MATRIX workload=$WORKLOAD sweep $PARAM=$VALUES reps=$REPS transports=$TRANSPORTS"

IFS=',' read -ra VALS <<< "$VALUES"
IFS=',' read -ra TS <<< "$TRANSPORTS"

for v in "${VALS[@]}"; do
  echo "=== cell $PARAM=$v ==="
  # Apply netem on the router (server->client path). Map the swept param to a flag.
  FLAGS=()
  case "$PARAM" in
    latency_ms)     FLAGS=(--latency "${v}ms") ;;
    jitter_ms)      FLAGS=(--latency 50ms --jitter "${v}ms") ;;
    loss_percent)   FLAGS=(--loss "${v}%") ;;
    bandwidth_mbps) FLAGS=(--bandwidth "${v}mbit") ;;
  esac
  ip netns exec router ttl network apply --iface "$ROUTER_IFACE" "${FLAGS[@]}" || true

  for t in "${TS[@]}"; do
    for rep in $(seq 1 "$REPS"); do
      id="$(basename "$MATRIX" .yaml)-${PARAM}${v}-rep${rep}"
      ip netns exec client ttl experiment run \
        --transport "$t" --profile "$WORKLOAD" --host "$SERVER_IP" \
        --experiment "$id" --settle 500ms || { echo "run failed: $t $id"; }
    done
  done

  ip netns exec router ttl network clear --iface "$ROUTER_IFACE" || true
done

echo "done. Compare with: ttl results compare --latest $(( ${#VALS[@]} * ${#TS[@]} * REPS ))"

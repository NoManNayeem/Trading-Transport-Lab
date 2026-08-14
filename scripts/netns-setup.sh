#!/usr/bin/env bash
# Create the PRD §23 network-namespace topology inside a Linux host (the
# privileged gateway container or a Linux VM). This isolates the impaired path
# from the host network so tc/netem never touches a real interface (PRD §22).
#
#   client ns (10.10.1.2) --veth-- router ns --veth-- server ns (10.10.2.2)
#
# Apply netem on the router-side interfaces (veth-cr / veth-sr) to impair the
# path in each direction. Run the gateway in the server ns and ttl in the client
# ns (see scripts/run-matrix.sh).
set -euo pipefail

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "netns/tc are Linux-only; run inside the privileged container or a Linux VM." >&2
  exit 1
fi

teardown() {
  ip netns del client 2>/dev/null || true
  ip netns del router 2>/dev/null || true
  ip netns del server 2>/dev/null || true
}

if [[ "${1:-}" == "down" ]]; then
  teardown
  echo "topology removed"
  exit 0
fi

teardown # idempotent

ip netns add client
ip netns add router
ip netns add server

ip link add veth-c type veth peer name veth-cr
ip link add veth-s type veth peer name veth-sr

ip link set veth-c  netns client
ip link set veth-cr netns router
ip link set veth-s  netns server
ip link set veth-sr netns router

# Client link 10.10.1.0/24
ip -n client addr add 10.10.1.2/24 dev veth-c
ip -n router addr add 10.10.1.1/24 dev veth-cr
# Server link 10.10.2.0/24
ip -n server addr add 10.10.2.2/24 dev veth-s
ip -n router addr add 10.10.2.1/24 dev veth-sr

for ns in client router server; do ip -n "$ns" link set lo up; done
ip -n client link set veth-c up
ip -n router link set veth-cr up
ip -n router link set veth-sr up
ip -n server link set veth-s up

# Routing: client/server default via the router; enable forwarding in router.
ip -n client route add default via 10.10.1.1
ip -n server route add default via 10.10.2.1
ip netns exec router sysctl -w net.ipv4.ip_forward=1 >/dev/null

echo "topology up:"
echo "  client 10.10.1.2  ->  router  ->  server 10.10.2.2"
echo "  impair server->client egress:  ip netns exec router ttl network apply --iface veth-cr --latency 50ms --loss 1%"
echo "  run gateway in server ns:      ip netns exec server gateway"
echo "  run client in client ns:       ip netns exec client ttl experiment run --host 10.10.2.2 ..."

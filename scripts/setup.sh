#!/usr/bin/env bash
# One-time local setup: generate dev certs, build Go binaries, install web deps.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "[1/4] Generating WebTransport dev certificate (ECDSA P-256, <14d)…"
bash scripts/gen-certs.sh

echo "[2/4] Generating protobuf code (Go + TS)…"
if command -v buf >/dev/null; then buf generate; else echo "  buf not found; skipping (code is committed)"; fi

echo "[3/4] Building Go binaries → bin/…"
mkdir -p bin
go build -o bin/gateway ./services/gateway
go build -o bin/ttl ./cmd/ttl
go build -o bin/loadgen ./services/loadgen

echo "[4/4] Installing web dependencies…"
npm install --workspace apps/web

echo "Done. Start the gateway (bin/gateway) then: bin/ttl experiment run --profile smoke"

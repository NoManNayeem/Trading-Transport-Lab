#!/usr/bin/env bash
# Summarize processed results and generate an HTML report (PRD §20, §19).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TTL="${TTL:-bin/ttl}"
LATEST="${1:-3}"

echo "Processed result files:"
ls -1 data/processed/*.json 2>/dev/null | tail -n "$LATEST" || echo "  (none)"

echo
"$TTL" results compare --latest "$LATEST"
"$TTL" report generate --latest "$LATEST" --output report.html
echo "Report: $ROOT/report.html"

#!/usr/bin/env bash
# Capture FE + report screenshots into screenshots/ using headless Chrome.
# Requires the stack running (docker compose up) and at least one stored run so
# the Reports page has data:  ttl experiment run --transport all --profile smoke
#
# Usage: bash scripts/capture-screenshots.sh
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SS="$ROOT/screenshots"
mkdir -p "$SS"

CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
[ -x "$CHROME" ] || CHROME="$(command -v google-chrome || command -v chromium || true)"
[ -n "$CHROME" ] || { echo "Chrome/Chromium not found; set CHROME=..." >&2; exit 1; }

PROFILE="$(mktemp -d)"
shot() { # url outfile
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
    --user-data-dir="$PROFILE" --window-size=1400,1000 --virtual-time-budget=9000 \
    --screenshot="$SS/$2" "$1"
  echo "  → $2"
}

echo "Generating a fresh report.html…"
if command -v ttl >/dev/null; then ttl report generate --latest 12 --output "$ROOT/data/report.html" || true
else docker exec ttl-gateway ttl report generate --latest 12 --output /app/data/report.html || true; fi

echo "Capturing…"
shot "http://localhost:5173/?view=benchmark"          "benchmark.png"
shot "http://localhost:5173/?view=reports"            "reports.png"
shot "http://localhost:5173/?view=dashboard&auto=1"   "dashboard.png"
shot "http://localhost:5173/?view=terminal&auto=1"    "terminal.png"
shot "file://$ROOT/data/report.html"                  "report.png"
echo "Done → $SS"

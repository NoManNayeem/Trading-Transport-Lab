# Screenshots

Images referenced by the root README.

| File | What it shows |
|------|---------------|
| `report.svg` | Benchmark report (p50 / p99 / p99.9 / throughput per run) — generated **without a browser** |
| `benchmark.png` | Benchmark tab — feature detection + RTT probe / workload table |
| `dashboard.png` | Live dashboard tab — streaming per-class throughput + stat tiles |
| `terminal.png` | Trading terminal tab — synthetic market data / order blotter / positions |

## Regenerating

`report.svg` is browserless — regenerate any time:

```bash
ttl report generate --latest 12 --output screenshots/report.svg
```

The PNGs are captured from the running app (http://localhost:5173):

- **In-app**: the Reports tab has **Download PNG / PDF** buttons (run in-page — work even if CLI/headless Chrome is restricted).
- **OS screenshot**: deep-link a tab, e.g. `http://localhost:5173/?view=dashboard&auto=1`, and use your OS screenshot tool.
- **Automated**: `bash scripts/capture-screenshots.sh` (requires headless Chrome/Chromium).

Tip: use a ~1440px-wide window; the README renders images at responsive widths. Dark mode matches the app's default theme.

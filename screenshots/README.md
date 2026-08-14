# Screenshots

Capture UI screenshots here and reference them from the root README. Suggested
filenames (referenced by the README's responsive `<img>` tags):

| File | What to capture |
|------|-----------------|
| `benchmark.png` | Benchmark tab — feature detection + RTT probe / workload table |
| `dashboard.png` | Live dashboard tab — streaming per-class throughput chart + table |
| `terminal.png` | Trading terminal tab — market data / order blotter / positions |
| `report.png` | Generated HTML report (`ttl report generate`) — overview + charts |
| `cli.png` | Terminal showing `ttl experiment run` + `ttl results list` |

`report.svg` here is generated **without a browser**:

```bash
ttl report generate --latest 12 --output screenshots/report.svg
```

Ways to capture the PNGs (no CLI browser access needed for the first two):
- **In-app**: open the **Reports** tab and click **Download PNG / PDF** (runs in-page; works even if CLI/headless Chrome is org-restricted).
- **OS screenshot**: deep-link a tab via `http://localhost:5173/?view=dashboard&auto=1` and use your OS screenshot tool.
- **Automated**: `bash scripts/capture-screenshots.sh` (needs headless Chrome/Chromium).

Tips:
- Use a ~1440px-wide window; PNG. The README renders them at responsive widths.
- Dark mode matches the app's default theme.

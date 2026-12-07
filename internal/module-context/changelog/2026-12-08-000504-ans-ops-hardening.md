### 2026-12-08 — Bounded async backup and escrow

- `backup.Service` and `keyescrow.Service` now track in-flight goroutines with a
  WaitGroup and expose `Wait`/`Close`; key escrow got a 30s timeout.
- Card: ans-ops-hardening

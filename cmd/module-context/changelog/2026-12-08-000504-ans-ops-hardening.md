### 2026-12-08 — Graceful worker shutdown and metrics wiring

- SIGTERM now cancels and waits for a running backup/key-escrow worker with a
  30s bound, then closes the store.
- Wired the Prometheus registry into the API.
- Card: ans-ops-hardening

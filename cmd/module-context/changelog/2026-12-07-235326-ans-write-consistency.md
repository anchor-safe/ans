### 2026-12-07 — Bounded HTTP server

- Added read/write/idle timeouts and a 64 KiB header limit; handlers run with a
  30s context deadline.
- `/readyz` requires a known leader when a leader resolver is configured.
- Card: ans-write-consistency

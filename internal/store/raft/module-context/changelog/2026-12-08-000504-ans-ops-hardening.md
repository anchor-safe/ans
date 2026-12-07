### 2026-12-08 — Raft logs reach slog

- Replaced `raft.Config.LogOutput = io.Discard` with a writer that routes
  debug lines to debug and error/failure lines to warn.
- Command payloads are never interpolated; no secret values are logged.
- Card: ans-ops-hardening

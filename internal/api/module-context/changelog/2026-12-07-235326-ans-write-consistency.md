### 2026-12-07 — Atomic audited writes and per-project locks

- Data and identity writes use the audited store path so the mutation and its
  audit event commit or roll back together; audit failure returns 503.
- Cluster/backup/escrow audit is best-effort and no longer returns 503 after the
  effect.
- Writes serialize per project; reads are lock-free. The server bounds request
  lifetime and readiness requires a known leader.
- Card: ans-write-consistency

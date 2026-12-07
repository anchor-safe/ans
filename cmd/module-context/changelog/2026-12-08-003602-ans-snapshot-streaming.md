### 2026-12-08 — Snapshot source adapters and restore limit

- `ans-backend` wires bbolt/Raft streaming snapshot adapters into the backup
  service; `restore` gained `--max-bytes`.
- Card: ans-snapshot-streaming

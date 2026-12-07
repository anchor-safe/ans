### 2026-12-08 — Raft snapshots stream from one read transaction

- `FSM.Snapshot` now captures a read transaction; `Persist` streams the
  schema-3 document and `Release`/`Persist` rolls the transaction back.
- Snapshot state stays consistent with the snapshot index and no full document
  is materialized.
- Card: ans-snapshot-streaming

### 2026-12-07 — Snapshot restore validates the document

- `FSM.Restore` now calls `Document.Validate` before touching bbolt, so an
  invalid schema, missing store id, or invalid/duplicate refs leave state unchanged.
- Empty project/secret maps in Raft snapshots are normalized before validation.
- Card: ans-security-hardening

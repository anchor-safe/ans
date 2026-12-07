### 2026-12-07 — Raft commands carry atomic audit

- `put_project`, `delete_project` and `delete_identity` append their optional
  audit events inside the same FSM transaction.
- Audit append failure returns `audit_unavailable` and rolls back the mutation.
- Card: ans-write-consistency

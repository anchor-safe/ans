### 2026-12-07 — Identity audit atomicity

- `authz.AuditedStore` gained `DeleteIdentityWithAudit`; update and delete now
  commit with their audit event on bbolt/Raft.
- Card: ans-write-consistency

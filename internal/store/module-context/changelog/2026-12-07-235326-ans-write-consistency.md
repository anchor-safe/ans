### 2026-12-07 — Audited store contract

- Added additive `AuditedStore` for atomic project put/delete plus audit.
- bbolt applies data and audit in one transaction; `ErrAuditUnavailable` signals
  a rolled-back mutation.
- Card: ans-write-consistency

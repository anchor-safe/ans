# Write Consistency Tasks

## Phase Contract

Inputs: `spec.md`, constitution, module contexts for `internal/api`, `internal/store`, `internal/store/raft`, `internal/authz`, `cmd`.
Outputs: atomic audited data/identity writes, per-project locking, bounded HTTP, leader-aware readiness, tests and docs.
Stop if: a change requires a persisted schema migration beyond additive command fields.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/store/store.go`, `internal/store/bbolt`, `internal/store/raft` | T1.1, T1.2 |
| `internal/authz`, `internal/store/bbolt/identity.go`, `internal/store/raft/identity.go` | T1.3 |
| `internal/api/handlers.go`, `secrets.go`, `projects.go`, `identities.go` | T2.1, T2.2 |
| handler/audit failure tests | T2.3 |
| `internal/api/router.go`, `cmd/ans-backend/main.go` | T3.1, T3.2 |
| docs, module contexts, changelogs | T4.2 |

## Implementation Context

- MVP Goal: make data/identity writes and their audit events one commit; remove the global write lock; bound requests and readiness.
- Acceptance Boundaries: AC-001 — AC-006.
- Key Rules:
  - Data and audit share one bbolt transaction / Raft command; failure rolls both back.
  - Cluster/backup/escrow are best-effort audit and must not return 503 after the effect.
  - Reads stay lock-free; writes serialize per project, not per process.
- Data/Domain Invariants:
  - `store.Store` and `authz.Store` remain unchanged for callers that do not need audited writes.
  - Existing audit IDs, retention and snapshot format stay compatible.
  - Per-project locks must not deadlock or leak on error paths.
- Contracts/Protocols:
  - `store.AuditedStore` is additive; `authz.AuditedStore` gains `DeleteIdentityWithAudit`.
  - HTTP server timeouts: read 30s, write 60s, idle 120s, header 64 KiB.
  - `readyz` is 503 when a Raft node is neither leader nor knows a leader.
- Proof Signals: rollback tests, race suite, readiness test, full gates.
- Out of Scope: streaming snapshots, metrics/tracing, worker shutdown, chart PDB/NetworkPolicy/TLS, supply chain.

## Phase 1: Atomic Store Audit

Goal: persist data/identity mutations and their audit event as one transaction.

- [x] T1.1 Add `store.AuditedStore` and implement `PutProjectWithAudit`/`DeleteProjectWithAudit` in bbolt using one `db.Update` with `appendAuditTx`. Touches: internal/store/store.go, internal/store/bbolt/bbolt.go, internal/store/bbolt/audit.go, internal/store/bbolt/refs.go, internal/store/bbolt/audit_test.go
      Proof: test internal/store/bbolt/audit_test.go TestAtomicProjectAudit
- [x] T1.2 Implement the Raft `PutProjectWithAudit`/`DeleteProjectWithAudit` command fields and apply the audit in the same FSM transaction; add rollback tests. Touches: internal/store/raft/store.go, internal/store/raft/fsm.go, internal/store/raft/refs.go, internal/store/raft/snapshot_test.go, internal/store/raft/store_test.go
      Proof: test internal/store/raft/store_test.go TestStoreProjectAudit
- [x] T1.3 Extend `authz.AuditedStore` with `DeleteIdentityWithAudit`, implement it in bbolt/Raft/authztest, and use atomic audit for identity update/delete. Touches: internal/authz/store.go, internal/authz/authztest/storetest.go, internal/store/bbolt/identity.go, internal/store/raft/identity.go, internal/store/raft/identity_test.go, internal/api/identities.go
      Proof: test internal/store/bbolt/audit_test.go TestAtomicIdentityDeleteAudit

## Phase 2: API Atomic Path

Goal: handlers stop committing first and auditing later; effects without atomic audit no longer report 503 after success.

- [x] T2.1 Refactor `putProject` to accept an event builder, call `store.AuditedStore` when available, write stdout once, and fall back for in-memory stores. Touches: internal/api/handlers.go, internal/api/secrets.go, internal/api/projects.go, internal/api/api_test.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny
- [x] T2.2 Route `deleteProject`, identity update/delete through the audited path; switch cluster membership, backup and key-escrow handlers to best-effort `emit`. Touches: internal/api/projects.go, internal/api/identities.go, internal/api/cluster.go, internal/api/backups.go, internal/api/keyescrow.go, internal/api/api_test.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny
- [x] T2.3 Add tests that an invalid/failed audit rolls back the data/identity write and that cluster/backup/escrow return success with a best-effort audit. — Touches: internal/api/audit_emit_test.go, internal/api/applications_test.go, internal/api/api_test.go, internal/api/identities_test.go, internal/store/bbolt/audit_test.go, internal/store/raft/store_test.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny

## Phase 3: Concurrency and HTTP Reliability

Goal: writes serialize per project; requests are time-bounded; readiness reflects leadership.

- [x] T3.1 Add a keyed per-project lock manager, replace `Server.mu` on write handlers with project locks, and remove read locks from read handlers. Touches: internal/api/router.go, internal/api/handlers.go, internal/api/secrets.go, internal/api/projects.go, internal/api/locks.go, internal/api/locks_test.go
      Proof: test internal/api/locks_test.go TestKeyedLocksSerializeSameProject
- [x] T3.2 Add read/write/idle/header timeouts and a bounded handler context; make `/readyz` require a known leader via `LeaderResolver`. — Touches: cmd/ans-backend/main.go, internal/api/handlers.go, internal/api/router.go, internal/api/middleware.go, internal/api/readiness_test.go, internal/api/timeout_test.go
      Proof: test internal/api/readiness_test.go TestReadinessRequiresKnownLeader

## Phase 4: Validation and Closeout

Goal: leave a gated package with docs aligned to behavior.

- [x] T4.1 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `staticcheck ./...`, `govulncheck ./...`, `helm lint deploy/helm`, and focused tests; record proofs. — Touches: internal/api/locks_test.go, internal/api/api_test.go, internal/api/audit_emit_test.go, internal/api/readiness_test.go, internal/api/timeout_test.go, internal/store/bbolt/audit_test.go, internal/store/raft/store_test.go
      Proof: command exit=0 go test -race ./...
- [x] T4.2 Update module contexts, `docs/runbook.md`, `docs/argo.md` and changelog fragments for atomic audit, locks, timeouts and readiness. — Touches: docs/runbook.md, docs/argo.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, internal/module-context/context.md, cmd/module-context/context.md, internal/api/module-context/changelog/, internal/store/module-context/changelog/, internal/store/raft/module-context/changelog/, cmd/module-context/changelog/, internal/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T2.1, T2.3
- AC-002 -> T1.3, T2.2, T2.3
- AC-003 -> T2.2, T2.3
- AC-004 -> T3.1
- AC-005 -> T3.2
- AC-006 -> T4.1, T4.2

## Notes

- `store.AuditedStore` is optional; in-memory test stores keep the fallback and are not required to implement it.
- Cluster membership is a Raft configuration change and cannot share the data transaction; best-effort audit is the accepted interim contract.
- No persisted schema change: commands gain optional `audit`/`audit_max` fields only.

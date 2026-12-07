# Audit Hardening Tasks

## Phase Contract

Inputs: `spec.md`, existing identity/audit store and API surfaces.
Outputs: atomic identity+audit writes, bounded deny audit, tests and docs.
Stop if: an atomic path would change the identity JSON, audit schema or backup format.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/authz/store.go, internal/store/storetest/storetest.go, storetest/audit_test.go | T1.1 |
| internal/store/bbolt/identity.go, bbolt/audit.go, bbolt/audit_test.go | T1.2 |
| internal/store/raft/identity.go, raft/audit.go, raft/store.go, raft/audit_test.go | T1.3 |
| internal/api/identities.go, audit_atomic_test.go, auth_test.go, cluster_membership_test.go, audit_emit_test.go | T2.1 |
| internal/api/handlers.go, router.go, audit_queue_test.go | T3.1 |
| docs/runbook.md, docs/auth.md | T4.1 |
| test/audit/read_test.go | T4.2 |

## Implementation Context

- MVP Goal: no identity token without its audit event; bounded deny-audit concurrency.
- Acceptance Boundaries: AC-001 through AC-004; atomic create/rotate first, then the deny bound.
- Key Rules: add `authz.AuditedStore.PutIdentityWithAudit(ctx, identity, event, retention)`; do not change `authz.Store`. bbolt uses one transaction, Raft one command. API create/rotate build a filled audit event, call the atomic method, write stdout on success, map conflict to `409` and other failures to `503`; do not call `emitCritical` there. Deny `emit` uses a fixed 16-slot semaphore; when full, log and drop, never change the response. Allow `emitCritical` stays fail-closed.
- Data/Domain Invariants: identity JSON, audit record, schema 3, backups and API responses unchanged; old stores keep working.
- Contracts/Protocols: no new public HTTP/CLI surface; the internal `AuditedStore` interface is additive.
- Proof Signals: bbolt/raft atomic rollback tests, API failing-store tests, deny concurrency test, full existing audit/API/backup suites.
- Out of Scope: atomic update/delete/project/cluster/backup audit, configurable limit, metrics, WORM, SIEM, audit_read retention changes.

## Phase 1: Atomic Storage

Goal: make identity and audit one durable unit in both stores.

- [x] T1.1 Add the additive atomic interface and memory implementation — `authz.AuditedStore`, `PutIdentityWithAudit`, and the in-memory test store. Touches: internal/authz/store.go, internal/store/storetest/storetest.go, internal/store/storetest/audit_test.go
      Proof: test internal/store/storetest/audit_test.go TestMemoryAtomicIdentityAudit
- [x] T1.2 Implement the bbolt atomic write — factor the identity transaction and append the audit record in the same bbolt transaction; an invalid audit event rolls back the identity. Touches: internal/store/bbolt/identity.go, internal/store/bbolt/audit.go, internal/store/bbolt/audit_test.go
      Proof: test internal/store/bbolt/audit_test.go TestAtomicIdentityAudit
- [x] T1.3 Implement the Raft atomic command — carry the audit event on `put_identity`, apply identity and audit in one FSM transaction, and expose the store method. Touches: internal/store/raft/identity.go, internal/store/raft/audit.go, internal/store/raft/store.go, internal/store/raft/audit_test.go
      Proof: test internal/store/raft/audit_test.go TestRaftAtomicIdentityAudit

## Phase 2: Atomic API Paths

Goal: make create/rotate use the atomic operation and never leak a token on failure.

- [x] T2.1 Switch identity create/rotate to `PutIdentityWithAudit` — fill the event, write stdout only after commit, map hash conflict to `409` and audit failure to `503`; add failing-store tests. Touches: internal/api/identities.go, internal/api/audit_atomic_test.go, internal/api/auth_test.go, internal/api/cluster_membership_test.go, internal/api/audit_emit_test.go
      Proof: test internal/api/audit_atomic_test.go TestAtomicIdentityCreateAndRotate

## Phase 3: Bounded Deny Audit

Goal: remove the per-denial unbounded goroutine.

- [x] T3.1 Bound best-effort deny audit — a fixed semaphore in `emit`, drop-and-log when full, keep deny responses and `emitCritical` semantics; add a concurrency test. Touches: internal/api/handlers.go, internal/api/router.go, internal/api/audit_queue_test.go
      Proof: test internal/api/audit_queue_test.go TestDenyAuditConcurrencyBounded

## Phase 4: Documentation and Validation

Goal: leave the hardening reviewable and regression-tested.

- [x] T4.1 Document the atomic identity behavior and deny-audit bound — no lost token, old token preserved on rotation failure, best-effort deny drops. Touches: docs/runbook.md, docs/auth.md
      Proof: docs docs/runbook.md atomic
- [x] T4.2 Prove atomicity, bounds and compatibility — bbolt/raft rollback, API create/rotate failure, deny concurrency, existing audit/backup/UI suites. Touches: test/audit/read_test.go
      Proof: test test/audit/read_test.go TestAuditFailoverAndRestore

## Acceptance Coverage

- AC-001 -> T1.2, T1.3, T2.1, T4.2
- AC-002 -> T1.2, T1.3, T2.1, T4.2
- AC-003 -> T3.1, T4.2
- AC-004 -> T4.2

## Notes

- Keep the event value-free; reuse `audit.Event` and the FSM-assigned ID.
- A failed atomic command writes neither identity nor audit; a failed rotate leaves the old hash.
- Use a small constant for the deny bound (16) and log drops; no metrics in this feature.
- Do not change the identity JSON, audit schema, backup document or HTTP contracts.

# Replicated Audit Log and Read Surface Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/api.md`.
Outputs: ordered storage, API, UI and validation tasks with acceptance coverage.
Stop if: a task would make audit writes non-deterministic or expose values/tokens.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/audit/audit.go, audit_test.go | T1.1 |
| internal/store/store.go, storetest/storetest.go, storetest/audit_test.go | T1.1 |
| internal/store/raft/fsm.go, raft/audit.go, raft/audit_test.go | T1.2, T2.1 |
| internal/store/bbolt/audit.go, bbolt/audit_test.go | T1.2, T2.1 |
| internal/store/raft/snapshot.go, snapshot_test.go, bbolt/export.go, export_test.go | T1.3 |
| internal/backup/document.go, document_test.go | T1.3 |
| internal/config/config.go, config_test.go, cmd/ans-backend/main.go | T2.2 |
| internal/api/handlers.go, router.go, audit_emit_test.go | T2.3 |
| internal/api/projects.go, handlers.go, secrets.go | T2.4 |
| internal/api/identities.go, cluster.go, backups.go, keyescrow.go | T2.5 |
| internal/api/audit.go, audit_test.go, router.go | T3.1 |
| test/audit/read_test.go, internal/api/audit_test.go, internal/api/audit_emit_test.go | T3.2 |
| ui/src/audit.ts, audit.test.ts, api.ts, api.test.ts, pages/Audit.tsx, App.tsx, components/Layout.tsx, docs/ui/audit.png | T4.1 |
| docs/runbook.md, docs/auth.md, docs/ui.md | T5.1 |
| test/audit/drill.sh, Makefile, REPOSITORY_MAP.md | T5.2 |

## Implementation Context

- MVP Goal: durable replicated audit append/read with admin filters/pagination, retention, and fail-closed allow paths.
- Acceptance Boundaries: AC-001 through AC-008; storage/read first, then failure, UI and compatibility.
- Key Rules: FSM assigns sequence IDs; event `ts` comes from the emitting node; never store values/tokens/keys. Allow audit is critical (503 on append failure); deny audit is best-effort. Mutations append after the operation; a failure returns `503 audit_unavailable` and the client reconciles. Reads append after the read, before the response. Leader-only replicated audit; follower-local auth failures stay stdout-only.
- Data/Domain Invariants: `audit` bucket keyed by big-endian ID + `audit_meta.next_id`; retention count on append and age by leader prune; backup document gains additive `audit`; old backups restore empty; schema stays 3.
- Contracts/Protocols: `contracts/api.md`; `GET /v1/audit` admin-only, leader-forwarded, newest-first, opaque cursor, filters; response includes retention metadata.
- Proof Signals: FSM/store append/list/prune tests, filter/cursor API tests, fail-closed injection, restart/failover/restore, role matrix, UI build/tests, live drill.
- Out of Scope: atomic audit with mutations, follower-local replica forwarding, WORM/tamper evidence, CLI export, external SIEM streaming.

## Phase 1: Audit Storage Foundation

Goal: define the value-free record, store contract and replicated buckets before any API surface.

- [x] T1.1 Define the audit record and store contract — `Record{ID, Event}`, append/list/prune/filter types, and the in-memory test store. Touches: internal/audit/audit.go, internal/audit/audit_test.go, internal/store/store.go, internal/store/storetest/storetest.go, internal/store/storetest/audit_test.go
      Proof: test internal/store/storetest/audit_test.go TestMemoryAudit
- [x] T1.2 Add audit buckets and FSM commands — `audit`/`audit_meta`, deterministic ID assignment, append and prune apply paths in Raft and bbolt. Touches: internal/store/raft/fsm.go, internal/store/raft/audit.go, internal/store/raft/audit_test.go, internal/store/bbolt/audit.go, internal/store/bbolt/audit_test.go
      Proof: test internal/store/raft/audit_test.go TestAuditAppendListPrune
- [x] T1.3 Extend snapshots, export and backups — include retained audit records, restore them, and keep old backups compatible with an empty log. Touches: internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go, internal/store/bbolt/export.go, internal/store/bbolt/export_test.go, internal/backup/document.go, internal/backup/document_test.go
      Proof: test internal/store/raft/snapshot_test.go TestSnapshotRoundTrip

## Phase 2: Replicated Append and Retention

Goal: make append/list/prune usable by the API and keep storage bounded.

- [x] T2.1 Implement Raft/bbolt audit store methods — append batches, newest-first list with filters/cursor, prune by count/age, and sequence continuity. Touches: internal/store/raft/store.go, internal/store/raft/audit.go, internal/store/bbolt/audit.go
      Proof: test internal/store/raft/audit_test.go TestRaftAuditStore
- [x] T2.2 Add retention configuration and the leader prune loop — `audit.max_events`, `audit.max_age`, defaults, validation and periodic prune. Touches: internal/config/config.go, internal/config/config_test.go, cmd/ans-backend/main.go
      Proof: test internal/config/config_test.go TestAuditDefaults
- [x] T2.3 Add the audit sink and critical emit — stdout fan-out plus replicated append, `emitCritical` returning a retryable error, and Server wiring. Touches: internal/api/handlers.go, internal/api/router.go, internal/api/audit_emit_test.go, cmd/ans-backend/main.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny
- [x] T2.4 Make project/secret allow paths fail closed — list/read/reveal/resolve/write/delete audit appends gate the successful response. Touches: internal/api/projects.go, internal/api/handlers.go, internal/api/secrets.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny
- [x] T2.5 Make identity/cluster/backup/key-escrow allow paths fail closed — successful admin operations return `503` when their audit append fails. Touches: internal/api/identities.go, internal/api/cluster.go, internal/api/backups.go, internal/api/keyescrow.go
      Proof: test internal/api/audit_emit_test.go TestAuditFailClosedAllowAndDeny

## Phase 3: Read API and Integration

Goal: expose the retained log to admins and prove durability/failure behavior.

- [x] T3.1 Add `GET /v1/audit` — admin/root, leader-forwarded, `limit`/cursor, op/decision/caller/project/secret/request/time filters, retention metadata and invalid-input errors. Touches: internal/api/audit.go, internal/api/audit_test.go, internal/api/router.go
      Proof: test internal/api/audit_test.go TestAuditReadFiltersAndCursor
- [x] T3.2 Prove audit behavior end to end — filter/cursor pages, role matrix, injected append failure on allow and deny, restart/failover and backup/restore. Touches: test/audit/read_test.go, internal/api/audit_test.go, internal/api/audit_emit_test.go
      Proof: test test/audit/read_test.go TestAuditFailoverAndRestore

## Phase 4: Audit UI

Goal: let admins inspect and filter retained events without exposing values.

- [x] T4.1 Add the admin Audit page — API client/types, filter query builder, list/detail/pagination, nav/route guard and helper tests. Touches: ui/src/audit.ts, ui/src/audit.test.ts, ui/src/api.ts, ui/src/api.test.ts, ui/src/pages/Audit.tsx, ui/src/App.tsx, ui/src/components/Layout.tsx, docs/ui/audit.png
      Proof: test ui/src/audit.test.ts auditQuery

## Phase 5: Documentation and Gates

Goal: leave the feature reviewable and operationally safe.

- [x] T5.1 Document audit storage, retention, read API and failure reconciliation — backup/restore, leader-only scope, `503 audit_unavailable` handling. Touches: docs/runbook.md, docs/auth.md, docs/ui.md
      Proof: docs docs/runbook.md ANS_AUDIT_MAX_EVENTS
- [x] T5.2 Run the audit drill and gates — live append/read/restart, `go test -race`, UI tests/build, retention and failure checks. Touches: test/audit/drill.sh, Makefile, REPOSITORY_MAP.md
      Proof: chore test/audit/drill.sh

## Acceptance Coverage

- AC-001 -> T1.2, T2.1, T3.1, T3.2
- AC-002 -> T3.1, T3.2
- AC-003 -> T2.3, T3.1, T3.2
- AC-004 -> T1.3, T2.1, T3.2
- AC-005 -> T2.2, T3.2
- AC-006 -> T2.3, T2.4, T2.5, T3.2
- AC-007 -> T4.1, T5.2
- AC-008 -> T1.3, T2.3, T5.2

## Notes

- Keep audit records value-free; reuse `audit.Event` and add only the sequence envelope.
- The FSM must assign IDs and never read a clock; the emitting node supplies `ts`.
- `emit` remains best-effort for denies; `emitCritical` is only for successful allow paths.
- Mutations append after the operation in v1; document the `503` reconcile window.
- Retention must not break cursor pagination; evicted cursors return the next retained page or a clear `400`.

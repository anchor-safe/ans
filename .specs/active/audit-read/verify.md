---
report_type: verify
slug: audit-read
status: pass
docs_language: en
generated_at: 2026-11-27
---

# Verify Report: audit-read

## Scope

- snapshot: replicated audit log with admin read API, filters/cursor, retention, fail-closed allow paths, backup/restore and an admin Audit page.
- verification_mode: deep
- artifacts:
  - CONSTITUTION.md
  - .specs/active/audit-read/spec.md
  - .specs/active/audit-read/plan.md
  - .specs/active/audit-read/data-model.md
  - .specs/active/audit-read/contracts/api.md
  - .specs/active/audit-read/tasks.md
- inspected_surfaces:
  - internal/audit, internal/store (store, storetest, raft, bbolt), internal/backup
  - internal/api audit/emit/handlers/routes, internal/config, cmd/ans-backend
  - test/audit, ui/src audit/API/Audit page/Layout/App
  - docs/runbook.md, docs/auth.md, docs/ui.md

## Verdict

- status: pass
- archive_readiness: safe
- summary: all 13 tasks have observable proof, all 8 acceptance criteria are confirmed by passing tests, the live drill and a Chromium/Playwright UI run, and no blocker-level finding was found.

## Checks

- task_state: completed=13, open=0; `verify-task-state.sh audit-read` exits 0 with 13 proofs and 8 acceptance coverage lines.
- acceptance_evidence:
  - AC-001 -> `TestAuditReadFiltersAndCursor` sees one reveal event; `TestAuditFailoverAndRestore` covers append/read across failover; the handler is in the forward-only group, so a forwarded request is emitted once on the leader.
  - AC-002 -> `TestAuditReadFiltersAndCursor` covers filters and cursor pages; invalid limit/cursor/decision/time return 400.
  - AC-003 -> `TestAuditReadAuthorizationAndValidation` covers admin/root 200, viewer/editor 403, 401; response scan finds no value or token.
  - AC-004 -> `TestAuditFailoverAndRestore` and the live drill restart show the retained log after failover and restore.
  - AC-005 -> `TestAuditAppendListPrune`, `TestAuditStore`, `TestMemoryAuditRetention`, `TestRaftAuditStore` and `TestAuditDefaults` cover count/age eviction and limits.
  - AC-006 -> `TestAuditFailClosedAllowAndDeny` returns 503 for allow paths and keeps 403 for denies when append fails.
  - AC-007 -> Chromium/Playwright opened `/audit` as admin, filtered reveal events, opened the detail dialog, verified no value/token and confirmed a viewer is redirected; screenshot `docs/ui/audit.png`.
  - AC-008 -> `TestSnapshotRoundTrip` restores an old snapshot with an empty log; `TestExportImportDocument` roundtrips audit; stdout audit tests remain green.
- implementation_alignment:
  - FSM assigns sequence IDs; `audit`/`audit_meta` store records, snapshots and logical backups; older documents restore empty.
  - `GET /v1/audit` is admin-only, leader-forwarded, newest-first with opaque cursors and retention metadata.
  - Allow handlers use `emitCritical`; deny handlers use asynchronous best-effort `emit`; stdout remains unchanged.
  - Retention is bounded by config count and leader age pruning.

## Verification Matrix

| AC-ID | Task IDs | Evidence | Verdict |
|---|---|---|---|
| AC-001 | T1.2, T2.1, T3.1, T3.2 | `TestAuditReadFiltersAndCursor`; `TestAuditFailoverAndRestore`; forward-only route | pass |
| AC-002 | T3.1, T3.2 | `TestAuditReadFiltersAndCursor`; invalid query cases | pass |
| AC-003 | T2.3, T3.1, T3.2 | `TestAuditReadAuthorizationAndValidation`; response leak scan | pass |
| AC-004 | T1.3, T2.1, T3.2 | `TestAuditFailoverAndRestore`; live drill restart | pass |
| AC-005 | T2.2, T3.2 | `TestAuditAppendListPrune`, `TestAuditStore`, `TestMemoryAuditRetention`, `TestRaftAuditStore`, `TestAuditDefaults` | pass |
| AC-006 | T2.3, T2.4, T2.5, T3.2 | `TestAuditFailClosedAllowAndDeny` | pass |
| AC-007 | T4.1, T5.2 | Chromium/Playwright `AUDIT UI PASS`; `docs/ui/audit.png`; `auditQuery` tests | pass |
| AC-008 | T1.3, T2.3, T5.2 | `TestSnapshotRoundTrip` empty old log; `TestExportImportDocument`; stdout audit tests; live drill restart | pass |

## Errors

- none

## Warnings

- The fixed hourly age-prune cadence is covered by eviction tests, but a long-running leader cadence was not exercised in this run.

## Review

- major — internal/api/identities.go:147,268 — if the audit append fails after an identity create/rotate, the one-time token is no longer returned while the identity/token hash exists; the admin must delete or rotate after audit recovers.
- major — internal/api/handlers.go:598 — each denied request spawns an unbounded goroutine for the best-effort replicated append; a deny flood amplifies goroutines and Raft writes.
- minor — internal/api/audit.go:32 — every audit read appends an `audit_read` event, so heavy investigation consumes the same retention window it is inspecting.
- minor — cmd/ans-backend/main.go:397 — age pruning runs hourly and logs failures without retrying until the next tick.
- minor — ui/src/pages/Audit.tsx:85 — invalid datetime-local values are silently dropped instead of surfacing a validation message.

## Questions

- none

## Not Verified

- The fixed hourly prune cadence was not measured over a long-running deployment; eviction itself is unit-tested.
- No external SIEM forwarding, WORM/tamper evidence or CLI export exists; these are out of scope by spec.

## Next Step

- safe to archive

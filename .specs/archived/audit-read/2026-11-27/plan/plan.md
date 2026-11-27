# Replicated Audit Log and Read Surface Plan

## Phase Contract

Inputs: `spec.md`, existing audit/FSM/API/UI surfaces.
Outputs: implementation plan, `data-model.md`, `contracts/api.md`.
Stop if: fail-closed audit cannot be reconciled with the existing store/API contract.

## Goal

Persist audit events in the existing replicated FSM, expose them through an admin API and UI with filters/pagination, and keep the existing stdout audit. Successful operations fail closed when the audit append cannot be committed; denied operations stay denied.

## MVP Slice

- Durable append/read with admin authorization and filters: AC-001 through AC-003.
- Restart/failover/restore durability and retention: AC-004, AC-005.
- Fail-closed behavior, UI and compatibility: AC-006 through AC-008.

## First Validation Path

1. `go test -race ./internal/store/raft/ ./internal/api/` with audit append/read tests.
2. Start a single-node backend; perform reveal/list/mutation; query `/v1/audit` with filters and cursor.
3. Restart the backend and repeat the read; restore a backup and confirm retained events.
4. Stop a 3-node cluster's leader and confirm failover preserves the audit log.
5. Inject an audit append failure and confirm the successful operation returns `503`, while a deny still returns its denial.

## Scope

- `internal/audit`: record ID, filter/retention types; the stdout logger stays unchanged.
- `internal/store`: audit append/list/prune methods; bbolt and Raft implementations; FSM command(s); snapshots.
- `internal/backup`: additive audit field in the logical document; export/import.
- `internal/api`: audit sink wiring, `/v1/audit`, cursor/filters, admin-forward behavior.
- `internal/config`: retention limits.
- `ui/src`: Audit page, nav, API client, filters/pagination/detail.
- Docs and tests; no CLI and no external SIEM integration.

## Performance Budget

- Audit append adds one Raft entry per **successful audited operation**; read latency increases by one commit round-trip on the leader.
- Mutations become two entries (operation + audit) in v1. This is the accepted cost of a minimal store interface; atomic audit is a follow-up.
- Retention keeps the audit bucket bounded (default 10k events / 90 days), so snapshots/backups stay bounded.
- `/v1/audit` pages at 100 events by default, max 500; filters use an in-bucket cursor scan bounded by the page size plus one.
- No unbounded in-memory buffering: append/list/prune operate directly on bbolt.

## Implementation Surfaces

| Surface | Kind | Why |
|---|---|---|
| `internal/audit/audit.go` | modified | Record/ID, filter and retention types; stdout logger unchanged. |
| `internal/store/store.go` | modified | `AppendAudit`, `ListAudit`, `PruneAudit`. |
| `internal/store/bbolt/audit.go` | new | Bucket, sequence, list/filter/prune. |
| `internal/store/raft/audit.go` | new | FSM apply for append/prune and read helpers. |
| `internal/store/raft/fsm.go` | modified | Audit command and bucket initialization. |
| `internal/store/raft/snapshot.go` | modified | Export/restore audit records. |
| `internal/backup/document.go` | modified | Additive `audit` field. |
| `internal/api/audit.go` | new | `GET /v1/audit` handler, filters, cursor. |
| `internal/api/router.go`, `handlers.go` | modified | Route, sink wiring, critical emit. |
| `internal/config/config.go` | modified | `audit.max_events`, `audit.max_age`. |
| `ui/src/pages/Audit.tsx` | new | Admin audit list, filters, detail. |
| `ui/src/App.tsx`, `api.ts`, `format.ts` | modified | Nav/route, client, labels. |
| `docs/runbook.md`, `docs/auth.md` | modified | Retention, read API, failure semantics. |

## Bootstrapping Surfaces

- `data-model.md` defines the record/sequence/backup shape before storage code.
- `contracts/api.md` defines `/v1/audit` before handlers/UI.
- The FSM append/prune commands land before the API sink uses them.
- The UI consumes the API contract, not FSM internals.

## Architecture Impact

- Audit becomes replicated state in the existing bbolt FSM; snapshots and logical backups carry it.
- The API's `emit` path fans out to stdout and the replicated sink; successful allow paths use a critical emit that can fail the response.
- No new service, no external dependency, no schema-version bump; old backups restore with an empty audit log.

## Acceptance Approach

- AC-001 -> FSM append test; API reveal yields exactly one event; forwarded request no duplicate.
- AC-002 -> fixed fixture, cursor walk, every filter, invalid limit/cursor.
- AC-003 -> admin/editor/viewer matrix, forward test, response/log leak scan.
- AC-004 -> restart, 3-node failover, backup/restore of retained events.
- AC-005 -> small count/age bounds, oldest eviction, bounded bucket, settings visible.
- AC-006 -> injected append failure on allow and deny paths.
- AC-007 -> UI helper tests, Access/Audit route guard, build, manual access matrix.
- AC-008 -> legacy backup without audit, stdout NDJSON unchanged, old clients ignore the endpoint.

## Data and Contracts

- Data model: new `audit` bucket plus `audit_meta` sequence; additive backup field; no store schema bump.
- Contract: `contracts/api.md` for `GET /v1/audit`, filters, cursor, errors.
- Existing `/v1` and backup schema stay additive-compatible.
- No secret values, tokens or keys in the audit record.

## Implementation Strategy

- DEC-001 Replicated audit in the existing FSM and logical backup
  Why: one durable, consistent copy across nodes; reuses Raft, snapshots and restore; no new service.
  Tradeoff: audit volume shares the Raft log and backup with data; retention must be strict.
  Affects: raft FSM/snapshot, bbolt, backup, API.
  Validation: restart/failover/restore tests show the same retained events.

- DEC-002 Separate `audit_append` entries after successful operations in v1
  Why: the existing `store.Store`/`authz.Store` mutation signatures stay stable; the sink can be added without a broad atomic-command refactor.
  Tradeoff: a mutation may apply before its audit append fails; the API returns `503 audit_unavailable` and the client reconciles with a read/revision retry. Audit is not atomic with the mutation in v1.
  Affects: API emit path, store contract, docs.
  Validation: injected failure test confirms no success is reported; the runbook documents reconciliation.

- DEC-003 Deny events are best-effort; allow events are fail-closed
  Why: a deny is already safe, so an audit failure must not turn it into an allow; a success without an audit record would violate the audit invariant.
  Tradeoff: a failed deny audit can be missing from the replicated log but remains on stdout.
  Affects: `emit`/`emitCritical`, auth/authorization paths.
  Validation: injected failure on allow and deny paths.

- DEC-004 Monotonic sequence + opaque cursor, newest-first reads
  Why: timestamps are not unique and retention can evict old events; a sequence gives stable pagination and a simple bbolt key.
  Tradeoff: cursor is node/local-log specific, not a timestamp; clients must treat it as opaque.
  Affects: FSM record, API, UI.
  Validation: cursor walk with retention and duplicate/id checks.

- DEC-005 Count and age retention in the FSM
  Why: bounded storage is required for snapshots, backups and backups of backups; count is enforced on append, age by a leader prune command.
  Tradeoff: age pruning needs a leader; without one, count still bounds growth but old events remain until a leader returns.
  Affects: FSM, config, backup size.
  Validation: small-bound test evicts oldest and keeps newest.

- DEC-006 Leader-served audit reads with the existing barrier
  Why: consistent with committed state and the existing read path.
  Tradeoff: followers forward; a read is unavailable without a leader/quorum.
  Affects: API router/forward, store read path.
  Validation: follower forward test and leader-loss `503`.

- DEC-007 Leader-only replicated audit; follower-local auth failures stay stdout-only
  Why: followers cannot propose Raft commands; forwarding every local auth failure would add an internal write path and recursion risk.
  Tradeoff: a follower-local `auth_expired` or `/me` event may not appear in the replicated view.
  Affects: auth middleware, docs.
  Validation: documented gap; leader-served operations covered.

- DEC-008 Additive audit field in the logical backup; empty for old backups
  Why: keeps schema 3 and makes restore forward/backward compatible.
  Tradeoff: backup size grows with retained events; operators may need a shorter backup retention.
  Affects: backup document, bbolt/raft export/import, restore.
  Validation: old fixture restores with an empty log; new backup roundtrips.

- DEC-009 Admin-only UI page, no CLI and no live stream
  Why: audit is sensitive; the API/UI are the requested surfaces and polling is sufficient.
  Tradeoff: no export/alerting; operators still ship stdout to their SIEM.
  Affects: UI routes/nav, docs.
  Validation: role matrix and UI build/tests.

## Incremental Delivery

### MVP (First Value)

- Durable append/read with admin auth, filters and cursor: AC-001 through AC-003.
- Validate with FSM/API tests and a live single-node drill.

### Iterative Expansion

- Restart/failover/restore and retention: AC-004, AC-005.
- Fail-closed failure paths, UI and compatibility: AC-006 through AC-008.
- Validate with the 3-node suite, backup/restore and UI build.

## Sequencing Notes

1. Data model + API contract.
2. Audit record/bucket, FSM append/prune, snapshot/backup.
3. Store methods and API sink/critical emit.
4. `/v1/audit` handler and filters.
5. UI page/nav/client.
6. Retention/config/docs and full gates.

## Risks

- Audit volume grows the Raft log and backups.
  Mitigation: strict count/age retention; page size limits; monitor bucket size.
- A mutation may apply before audit append fails.
  Mitigation: `503 audit_unavailable`, request ID, documented reconcile/retry; atomic audit is a follow-up.
- Fail-closed audit turns an audit outage into an API outage.
  Mitigation: audit uses the same quorum as the operation; retryable 503; monitoring.
- Cursor gaps during retention/prune.
  Mitigation: sequence keys; if the cursor is evicted, return the next retained page or a clear 400.
- Follower-local events are missing from the replicated view.
  Mitigation: document leader-only scope; keep stdout as the complete node-local stream.
- Backup size/restore time increases.
  Mitigation: retention; document backup retention separately.
- Audit read itself creates an audit event, causing growth.
  Mitigation: audit `audit_read` as a normal bounded event; retention applies; no recursive read of audit events.

## Rollout and Compatibility

- No schema bump; old backups and snapshots restore with an empty audit log.
- The endpoint and UI are additive; old clients ignore them.
- Existing stdout audit and request IDs are unchanged.
- Retention defaults apply on first start; operators can tune them.
- No automatic destructive action; pruning is bounded and oldest-first.

## Validation

- Unit: FSM append/list/prune, filters/cursor, retention, backup roundtrip.
- API: role matrix, forward, injected audit failure, leak scan.
- Integration: restart, 3-node failover, backup/restore.
- UI: helper tests, route guard, build, manual access matrix.
- Docs: runbook retention/failure/reconcile; auth admin-only.

## Constitution Compliance

- No secret values or tokens in audit; deny-by-default and the admin boundary are preserved; audit is replicated and fail-closed for successful allow operations; no new external service or key handling change.

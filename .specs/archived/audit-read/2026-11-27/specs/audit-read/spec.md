# Replicated Audit Log and Read Surface

## Scope Snapshot

- In scope: a durable, replicated audit log with an admin read API and UI, retention, and backup/restore behavior.
- Out of scope: WORM/tamper-evident storage, external SIEM streaming, alerting, CLI export, and per-field audit policy.

## Goal

Admins can inspect who did what, when, and with which decision from the product itself, including after a node restart or failover. Audit events become part of the replicated state instead of existing only in process stdout, while secret values and token material remain absent from the log.

## Primary User Flow

1. A request is served and its audit event is appended to the replicated log.
2. An admin opens **Audit** in the UI, filters by operation, decision, caller, project or time, and inspects an event.
3. The same data is available through `GET /v1/audit` with cursor pagination.
4. After a restart, failover or restore, retained events are still readable.
5. Failure: if a successful operation cannot be audited, it fails closed; a denied operation stays denied.

## MVP Slice

- Durable append/read with admin authorization, filters and pagination: AC-001 through AC-003.
- Durability, retention and failure semantics: AC-004 through AC-006.
- UI and compatibility: AC-007, AC-008.

## Scope

- `internal/audit`: event model, replicated sink contract and retention policy.
- `internal/store/raft` and `internal/store/bbolt`: audit storage, snapshots, backup documents and restore.
- `internal/api`: admin read endpoint, filters, cursor pagination and authorization.
- `ui/src`: admin Audit page with list, filters and detail.
- Docs, configuration and tests; existing stdout audit remains.

## Context

- Today audit events are NDJSON on stdout only; the backend keeps no queryable history.
- `audit.Event` already excludes values and tokens and carries a request ID, caller fingerprint, op, decision and duration.
- The Raft FSM, its snapshots and logical backups are the only replicated durable state; adding audit there makes the log consistent across nodes.
- The API already fails closed without quorum and reads on the leader use a per-term barrier, so an audit read can reuse that consistency path.
- Forwarded requests are handled once on the leader; audit emission must not duplicate events across the forwarding hop.

## Requirements

- RQ-001 Every audited operation MUST produce exactly one event, including allow and deny decisions; forwarding MUST NOT duplicate it.
- RQ-002 Events MUST be appended to a durable, replicated audit log; committed events MUST survive restart, failover and restore from a backup that contains them.
- RQ-003 If a successful operation cannot be audited, the operation MUST fail closed with a retryable error; a denied operation MUST remain denied even if its audit append fails.
- RQ-004 The log MUST be bounded by event count and age, with configurable defaults and oldest-first eviction; it MUST NOT grow without limit.
- RQ-005 The admin API MUST expose `GET /v1/audit` newest-first with `limit`, opaque cursor, and filters for operation, decision, caller, project, secret and time range.
- RQ-006 Audit reads MUST be leader-served and consistent with committed events, and MUST NOT return secret values, tokens or key material.
- RQ-007 Audit data MUST be included in FSM snapshots, logical backups and restore; a backup without audit data MUST restore with an empty log, not fail.
- RQ-008 The UI MUST provide an admin-only Audit page with filters, pagination and event detail; non-admin users MUST NOT see the page or its data.
- RQ-009 Event identity and ordering MUST be stable enough for cursor pagination: no duplicates, no skipped retained events during a read.
- RQ-010 The existing NDJSON stdout audit and request-ID correlation MUST remain unchanged.
- RQ-011 The event schema MUST be additive and versioned, and MUST NOT gain value, token, key or plaintext fields.
- RQ-012 Retention, compaction and audit writes MUST NOT deadlock the cluster or block reads indefinitely; resource limits MUST be documented.

## Out of Scope

- WORM/immutable storage, cryptographic hash chains, tamper evidence and external notarization.
- Streaming to Loki/Vector/SIEM from the backend; the existing stdout pipeline remains the integration point.
- Alert rules, anomaly detection, scheduled reports and CSV/JSON export.
- Per-project retention, legal hold and selective deletion.
- A CLI audit command; the API and UI are the read surface.

## Acceptance Criteria

### AC-001 Append and read one event

- **Given** a running cluster and an admin token
- **When** a reveal request is served
- **Then** `GET /v1/audit` returns exactly one matching event with the operation, caller, decision, project/secret/field, timestamp and request ID; a forwarded request does not create a duplicate.
- Evidence: API/FSM test asserting one event per request and no value/token fields.

### AC-002 Filtering and pagination

- **Given** a log containing many events across operations, decisions, callers and projects
- **When** an admin pages with `limit` and an opaque cursor and applies filters
- **Then** results are newest-first, match every filter, contain no duplicates or skipped retained events, and reject invalid limits/cursors with `400`.
- Evidence: table-driven API test with a fixed event fixture and cursor walk.

### AC-003 Authorization and non-disclosure

- **Given** an admin, editor and viewer
- **When** they call `GET /v1/audit`
- **Then** only admin/root succeeds, follower calls forward to the leader, and no response, log or audit event contains a secret value or token.
- Evidence: role matrix, forward test and leak scan on the response.

### AC-004 Durability across restart, failover and restore

- **Given** committed audit events
- **When** a node restarts, leadership moves, or a backup containing the log is restored
- **Then** the retained events are still readable with the same ordering; events not in the backup are absent, not corrupted.
- Evidence: node restart, 3-node failover and backup/restore integration test.

### AC-005 Retention

- **Given** a configured maximum count or age
- **When** the log exceeds the bound
- **Then** the oldest events are evicted first, newer events remain readable, and storage stays bounded; an admin can see the active retention settings.
- Evidence: retention unit/integration test with a small bound.

### AC-006 Fail-closed audit failure

- **Given** a cluster that cannot commit the audit append
- **When** a successful operation would otherwise complete
- **Then** the operation returns a retryable error and no success is reported; a denied operation still returns its denial.
- Evidence: injected append failure test for allow and deny paths.

### AC-007 Audit UI

- **Given** an admin on the Access/Audit navigation
- **When** they open Audit and apply filters or open an event
- **Then** the page lists retained events, paginates, shows detail, and exposes no values/tokens; a non-admin cannot reach the page or API.
- Evidence: UI tests for filter/format helpers, build, and a manual access matrix.

### AC-008 Compatibility

- **Given** an existing installation or backup without audit data
- **When** it starts or restores with the new version
- **Then** the cluster serves normally with an empty audit log, existing stdout audit is unchanged, and old clients ignore the new endpoint.
- Evidence: upgrade/restore test and legacy backup fixture.

## Assumptions

- Audit is fail-closed for successful operations; a deny is never converted into an allow by an audit failure.
- Default retention is 10,000 events or 90 days, whichever is reached first; both are configurable.
- The read API is admin/root only; viewers and editors cannot read audit data.
- The UI is an admin-only page with polling/refresh, not a live stream.
- Audit data is part of the logical backup; operators may choose a shorter backup retention than the live log.
- The plan must choose the write path (same Raft entry as the operation, batched async with a durable queue, or another mechanism) without breaking fail-closed semantics.

## Edge Cases

- Audit append succeeds but the operation fails: the event records the deny/failure decision, not a false success.
- Audit append fails after a write was applied: the API must not report a success it cannot audit; the plan defines the compensating behavior.
- A cursor points at an evicted event: return the next retained page or a clear `400`, never a partial silent gap.
- Retention runs during a read: results remain ordered and bounded; no duplicate event IDs.
- A follower receives a forwarded request: exactly one event is appended, on the node that serves the operation.
- An old backup has no audit bucket: restore creates an empty log and serves normally.
- The audit log is full and retention cannot evict: the append fails closed rather than dropping the newest event.
- Event volume spikes: limits and backpressure are documented; no unbounded memory growth.

## Open Questions

- Should read-only operations be audited synchronously with their response, or batched in a way that still satisfies fail-closed semantics? The plan must choose and document the latency trade-off.
- Should audit events be included in every data backup by default, or should operators opt in to a separate audit backup?
- Should follower-local authentication failures be forwarded into the replicated log, or is leader-served audit sufficient?
- Are the default limits 10,000 events / 90 days acceptable, and what configuration names should expose them?

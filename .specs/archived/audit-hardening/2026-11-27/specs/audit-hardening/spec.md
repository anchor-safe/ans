# Audit Hardening

## Scope Snapshot

- In scope: atomic identity+audit writes for create/rotate, and a bounded best-effort queue for denied-operation audit appends.
- Out of scope: update/delete atomicity, audit retention changes, metrics, WORM, and external audit sinks.

## Goal

Close the two reliability gaps found in the audit review: an identity token can no longer be persisted without its audit record (or lost when the audit append fails), and a flood of denied requests can no longer create an unbounded number of audit goroutines.

## Primary User Flow

1. An admin creates or rotates an identity; the identity and its `identity_create`/`identity_rotate` event commit together.
2. If the audit cannot commit, the API returns a retryable error and no new token is created; on rotation the old token stays valid.
3. A denied request still returns its denial; its replicated audit append is best-effort and bounded.
4. If the deny-audit bound is full, the event is dropped with a log entry, never turned into a different response.

## MVP Slice

- Atomic create/rotate with rollback semantics: AC-001, AC-002.
- Bounded deny audit and compatibility/regression evidence: AC-003, AC-004.

## Scope

- `internal/authz`: an additive `AuditedStore` interface; existing `Store` remains unchanged.
- `internal/store/bbolt` and `internal/store/raft`: one transaction/command for identity + audit.
- `internal/api`: create/rotate use the atomic path; `emit` bounds concurrent deny appends.
- Tests and runbook notes; no external API, schema or backup change.

## Context

- The current create/rotate path persists the identity, then appends audit separately. If the append fails, the API returns `503` but the one-time token is already lost (create) or the identity is already rotated.
- The current `emit` starts one goroutine per denied request; a deny flood amplifies goroutines and Raft writes.
- Audit retention and the read API are already shipped; the `audit_read` retention feedback remains a separate concern.
- The identity and audit records already share a bbolt FSM, so an atomic write is local to one transaction or one Raft command.

## Requirements

- RQ-001 Identity create MUST persist the identity and its `identity_create` audit event atomically; a failed audit MUST leave no identity or token.
- RQ-002 Identity rotate MUST persist the new hash/expiry and its `identity_rotate` event atomically; a failed audit MUST leave the old token valid.
- RQ-003 The API MUST map an atomic audit failure to `503 not_ready` (or `409` for an existing hash) and MUST NOT return a token for a failed write.
- RQ-004 Denied-operation audit appends MUST be bounded by a fixed concurrent limit; excess events are dropped best-effort with a log entry, never blocking or changing the deny response.
- RQ-005 Successful allow paths MUST remain fail-closed; stdout audit and the existing replicated read/retention behavior MUST remain unchanged.
- RQ-006 The change MUST be additive: existing `authz.Store` implementations, identities, backups and API clients continue to work.

## Out of Scope

- Atomic audit for `identity_update`, `identity_delete`, project/secret mutations and cluster/backup actions.
- Configurable deny-audit limits, metrics, alerting, WORM/tamper evidence and external SIEM streaming.
- Changing `audit_read` behavior or retention defaults.

## Acceptance Criteria

### AC-001 Atomic identity creation

- **Given** an identity create whose audit event cannot be committed
- **When** the admin calls the create API
- **Then** the API returns `503`, no identity exists, and no token is returned; on success exactly one `identity_create` event is stored and the token is returned once.
- Evidence: bbolt/raft atomic-store test with an invalid/failing audit event; API test with a failing audited store.

### AC-002 Atomic identity rotation

- **Given** an existing identity with a working token
- **When** rotation cannot commit its audit event
- **Then** the API returns `503`, the old token still authenticates, and no rotation event exists; on success the old token fails, the new token works once and one event is stored.
- Evidence: atomic-store rotation test and API rotation test with a failing audited store.

### AC-003 Bounded deny audit

- **Given** a slow or unavailable audit store and a flood of denied requests
- **When** the server emits deny events
- **Then** concurrent audit appends never exceed the fixed bound, excess events are dropped with a log, and every request still receives its denial.
- Evidence: concurrency test with a blocking audit store and an atomic counter; HTTP deny test.

### AC-004 Compatibility and regressions

- **Given** existing identities, backups and allow paths
- **When** the hardened build starts and serves traffic
- **Then** identity/audit roundtrips, allow fail-closed behavior, stdout audit, read API and the UI still work.
- Evidence: existing audit/store/API suites plus a backup/restore roundtrip.

## Assumptions

- Use a new additive `authz.AuditedStore` interface; do not change `authz.Store`.
- bbolt writes identity + audit in one bbolt transaction; Raft uses one command with both payloads.
- Deny-audit concurrency is capped at 16; excess events are best-effort and dropped.
- A custom identity store that does not implement `AuditedStore` fails closed with `503` on create/rotate.
- No schema, backup format, API JSON or CLI change.

## Edge Cases

- An invalid audit event (missing time/op/decision) rolls back the identity write.
- A token-hash conflict returns `409` and writes neither the identity nor the audit event.
- Invalid name/bindings/expiry fail before the atomic write.
- A deny flood fills the bound: responses stay denial, events are dropped and logged.
- Shutdown with in-flight audit appends must not panic or block the request path.

## Open Questions

- Should update/delete also move to atomic audit in this feature, or stay post-operation?
- Is 16 the right deny-audit concurrency bound, or should it be configurable later?
- Should dropped deny events be counted in a status endpoint, or is a log line sufficient?

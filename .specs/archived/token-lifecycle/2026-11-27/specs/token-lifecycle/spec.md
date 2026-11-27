# Token Lifecycle

## Scope Snapshot

- In scope: optional expiry for scoped identity tokens (including explicit non-expiring tokens), rotation, and expiry visibility in the API, CLI and UI.
- Out of scope: last-used tracking, automatic expiry jobs, root rotation, per-token scopes and token hashing changes.

## Goal

Admins can issue time-limited credentials, explicitly opt into non-expiring tokens for long-lived service accounts, and rotate a compromised token without recreating the identity. Expired tokens stop authenticating immediately; existing tokens keep working.

## Primary User Flow

1. An admin creates an identity with a TTL (default 90 days) or explicitly chooses no expiry.
2. The token is shown once; the identity list shows the expiry date or `never`.
3. An expired token gets `401` and an audit `auth_expired` deny event.
4. An admin rotates an identity; the old token stops working and the new token is shown once.
5. Failure: callers cannot distinguish expired from invalid; admins see the state in the list.

## MVP Slice

- Optional expiry, explicit perpetual tokens, enforcement, rotation and list visibility: AC-001 through AC-004.
- UI and compatibility evidence: AC-005, AC-006.

## Scope

- `internal/authz`: optional `ExpiresAt`, expiry helper, token hashing unchanged.
- `internal/api`: create/update/list/rotate, auth enforcement, audit.
- `cmd/ans` and `internal/client`: create flags, expiry output, rotate command.
- `ui/src`: Access create/edit expiry, list state, rotate action.
- Docs and tests; no schema bump and no migration.

## Context

- Identities store only `TokenHash`; the root credential is configuration-only and has no expiry.
- Existing identities and backups have no `expires_at`; they must stay valid forever.
- Identity JSON is replicated in Raft and serialized in logical backups; an optional field is additive.
- `last_used_at` needs a throttled write on authentication; deferred.

## Requirements

- RQ-001 An identity MUST carry an optional `expires_at`; absent or `null` means it never expires.
- RQ-002 Create MUST accept `expires_in` seconds: omitted uses 90 days, `0` means never, `>0` means now plus the value; reject negative values and values over 10 years.
- RQ-003 Authentication MUST reject an expired token with `401` and emit an `auth_expired` deny event; root is unaffected.
- RQ-004 Update MUST accept `expires_in`: omitted preserves, `0` makes perpetual, `>0` sets now plus the value.
- RQ-005 An admin MUST be able to rotate an identity token: the old token stops immediately, the new token is returned once, root is refused, and the operation is audited as `identity_rotate`.
- RQ-006 List and single-identity views MUST return nullable `expires_at` and a computed `expired` flag.
- RQ-007 The CLI MUST support `token create --expires-in/--no-expiry`, show expiry in `token list`, and provide `token rotate <id>`.
- RQ-008 The Access UI MUST allow a TTL or no expiry on create/edit, show expiry state, and rotate with a one-time token panel.
- RQ-009 Existing identities, backups and old clients MUST remain compatible; no schema bump or migration.
- RQ-010 Token values MUST never appear in list/audit/log output; only create/rotate responses carry the secret.

## Non-Goals

- `last_used_at`, automatic deletion of expired identities, root rotation, per-token scopes and hash-algorithm changes.
- Deployment-level configuration of the default TTL in v1.

## Acceptance Criteria

### AC-001 Create finite and perpetual tokens

- **Given** an admin and an identity request
- **When** `expires_in` is positive, `0`, or omitted
- **Then** `expires_at` is now plus the value, `null`, or now plus 90 days; invalid values return `400`.
- Evidence: API tests for `3600`, `0`, omitted, negative and over-10-years values.

### AC-002 Expired tokens fail closed

- **Given** an identity whose `expires_at` is in the past
- **When** it calls any authenticated endpoint
- **Then** the API returns `401`, no value or metadata is returned, and an `auth_expired` deny event is audited; a valid perpetual identity still succeeds.
- Evidence: auth/API test with an injected clock and audit assertion.

### AC-003 Update and rotate

- **Given** an existing identity
- **When** an admin updates `expires_in` or rotates the token
- **Then** omitted update preserves expiry, `0` makes it perpetual, rotation invalidates the old token, returns the new token once, and root rotation returns `400`.
- Evidence: API tests for update, rotate, old-token rejection, new-token success, root refusal and `409` on hash collision.

### AC-004 CLI lifecycle

- **Given** the CLI and a backend
- **When** an admin runs create with `--expires-in`/`--no-expiry`, list, and rotate
- **Then** create prints the expiry, list shows the date or `never`, rotate prints the new token once, and invalid flags fail with usage errors.
- Evidence: `cmd/ans` tests for request bodies, output and exit behavior.

### AC-005 UI lifecycle

- **Given** the Access page
- **When** an admin creates, edits or rotates an identity
- **Then** the form offers TTL/never, the list shows an expiry badge or `never`, and rotation confirms before showing the one-time token.
- Evidence: UI helper tests for expiry labels plus `npm run build`/`npm test`.

### AC-006 Compatibility

- **Given** an identity or backup created before this feature
- **When** it is loaded by the new backend
- **Then** it has no `expires_at`, remains valid forever, and old clients ignore the new field.
- Evidence: store/restore compatibility test and a legacy JSON fixture test.

## Assumptions

- Default TTL is 90 days; perpetual tokens require explicit `0`/`--no-expiry`.
- Maximum TTL is 10 years; API values are integer seconds.
- Expiry uses the server clock in UTC; tests inject `Now`.
- Rotation preserves mode: perpetual stays perpetual; finite resets to 90 days unless `expires_in` is supplied.
- Expired identities remain listed and revocable; they are not auto-deleted.
- Existing tokens are grandfathered as never-expiring.

## Edge Cases

- Negative or oversized `expires_in`; empty or malformed body.
- Unknown identity returns `404`; root rotation returns `400`.
- Concurrent rotations: the last successful write wins; the earlier token becomes invalid.
- An expired identity can still be edited or made perpetual by an admin.
- A token hash collision on rotation returns `409` without changing the identity.

## Open Questions

- Should the 90-day default become deployment-configurable (`ANS_TOKEN_DEFAULT_TTL`) now or in a follow-up?
- Should rotation preserve the remaining lifetime instead of resetting to the default TTL?
- Is `last_used_at` the next follow-up, or should it wait for a throttled replicated write path?

---
report_type: verify
slug: token-lifecycle
status: pass
docs_language: en
generated_at: 2026-11-27
---

# Verify Report: token-lifecycle

## Scope

- snapshot: optional token expiry with explicit perpetual tokens, immediate enforcement, admin rotation and expiry visibility in API/CLI/UI.
- verification_mode: deep
- artifacts:
  - CONSTITUTION.md
  - .specs/active/token-lifecycle/spec.md
  - .specs/active/token-lifecycle/data-model.md
  - .specs/active/token-lifecycle/contracts/api.md
  - .specs/active/token-lifecycle/tasks.md
- inspected_surfaces:
  - internal/authz/authz.go, authz_test.go, authztest/storetest.go
  - internal/api/identities.go, auth.go, router.go, identities_test.go
  - internal/client/identity.go, client_test.go, identity_test.go
  - cmd/ans/token.go, cmd/ans/cli_test.go
  - internal/store/bbolt/export_test.go
  - ui/src/api.ts, api.test.ts, format.ts, format.test.ts, pages/Access.tsx
  - docs/auth.md, docs/runbook.md, test/token-lifecycle/drill.sh

## Verdict

- status: pass
- archive_readiness: safe
- summary: all 8 tasks have observable proof, all 6 acceptance criteria are covered by passing tests or the live drill, and no blocker-level review finding was found.

## Checks

- task_state: completed=8, open=0; `verify-task-state.sh token-lifecycle` exits 0 with 8 proofs.
- acceptance_evidence:
  - AC-001 -> `TestIdentityExpiryLifecycle` covers positive, `0`, omitted, negative and over-10-year `expires_in`.
  - AC-002 -> `TestExpiredIdentityRejected` returns 401, emits `auth_expired` deny, leaks no reason or token, and a perpetual identity still works.
  - AC-003 -> `TestIdentityExpiryLifecycle` covers update preserve/never, finite and perpetual rotation, old-token rejection, root 400 and missing 404; `authztest` covers hash rotation and duplicate-hash conflict.
  - AC-004 -> `TestCLITokenLifecycle` covers `--expires-in`, `--no-expiry`, mutual exclusion, list expiry/state and rotate output.
  - AC-005 -> `expiryLabel`/`expiresSoon` tests, `api.test.ts` request bodies, `npm run build`, and Access.tsx form/list/rotate surfaces.
  - AC-006 -> `TestIdentityExpiryJSON`, `TestExportImportDocument` and `TestRaftIdentityStoreContract/expiry` cover legacy JSON, bbolt export/import and Raft roundtrips.
- implementation_alignment:
  - `authz.Identity.ExpiresAt` is optional and additive; `Expired` treats the expiry instant as expired.
  - `ExpiryFromSeconds` enforces 0/never, positive values and the 10-year cap; default create TTL is 90 days.
  - `resolvePrincipal` rejects expired identities before authorization and before any route handler.
  - `rotateIdentity` replaces the hash, returns the token once, refuses root and maps hash conflicts to 409.
  - The CLI and Access page expose the same TTL/never semantics and rotate flow.

## Verification Matrix

| AC-ID | Task IDs | Evidence | Verdict |
|---|---|---|---|
| AC-001 | T2.1, T4.2 | `TestIdentityExpiryLifecycle`; live drill default expiry | pass |
| AC-002 | T2.2, T4.2 | `TestExpiredIdentityRejected`; drill expired token 401 + audit | pass |
| AC-003 | T2.1, T2.2, T4.2 | `TestIdentityExpiryLifecycle`; `authztest` rotate/duplicate hash; drill old 401/new 200 | pass |
| AC-004 | T3.1, T4.2 | `TestCLITokenLifecycle` | pass |
| AC-005 | T3.2, T4.2 | `expiryLabel`/`expiresSoon` tests; `api.test.ts`; `npm run build`; Access.tsx inspection | pass |
| AC-006 | T1.2, T2.1, T4.2 | `TestIdentityExpiryJSON`; `TestExportImportDocument`; `TestRaftIdentityStoreContract/expiry` | pass |

## Errors

- none

## Warnings

- The API's 409 rotate path is verified structurally (store duplicate-hash contract plus the handler mapping), not by forcing a random token collision end-to-end.
- The Access page interaction was inspected and built, but not exercised in a browser.

## Review

- minor — internal/api/identities.go:123 — the `expires_in` 400 message is repeated in create, update and rotate; a shared helper would prevent drift.
- minor — cmd/ans/token.go:125 — durations above the server's 10-year cap are sent to the API and rejected only there; a local check would fail faster.
- minor — internal/api/auth.go:62 — every request with an expired token emits an audit event, so a leaked expired token can generate log volume.

## Questions

- none

## Not Verified

- Forced 409 on rotate was not reproduced end-to-end because token generation is random; the store contract and handler mapping are inspected.
- The Access page was not driven in a browser; helper tests, TypeScript build and code inspection cover the implemented surfaces.

## Next Step

- safe to archive

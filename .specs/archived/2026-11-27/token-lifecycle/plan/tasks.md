# Token Lifecycle Tasks

## Phase Contract

Inputs: `spec.md`, `data-model.md`, `contracts/api.md`, existing identity/auth surfaces.
Outputs: ordered domain, API, CLI/UI and validation tasks with acceptance coverage.
Stop if: a task would change token hashing, the root credential or the storage schema.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/authz/authz.go, authz_test.go | T1.1 |
| internal/authz/authztest/storetest.go, internal/store/bbolt/export_test.go | T1.2 |
| internal/api/identities.go, router.go | T2.1 |
| internal/api/auth.go, identities_test.go | T2.2 |
| internal/client/identity.go, client_test.go, identity_test.go | T3.1 |
| cmd/ans/token.go, cmd/ans/cli_test.go | T3.1 |
| ui/src/api.ts, ui/src/pages/Access.tsx, ui/src/format.ts, ui/src/format.test.ts, ui/src/api.test.ts | T3.2 |
| docs/auth.md, docs/runbook.md | T4.1 |
| test/token-lifecycle/drill.sh, REPOSITORY_MAP.md | T4.2 |

## Implementation Context

- MVP Goal: optional token expiry with explicit perpetual tokens, immediate rejection of expired tokens, admin rotation and expiry visibility.
- Acceptance Boundaries: AC-001 through AC-006; create/enforce first, then rotate and UI.
- Key Rules: store only `token_hash`; `expires_at` is UTC and nullable; default 90 days; `0` means never; max 10 years; expiry rejects with `401` and `auth_expired` deny; rotation invalidates the old token and returns the new one once; root cannot rotate; no token value in list/audit/logs.
- Data/Domain Invariants: `authz.Identity.ExpiresAt *time.Time`; absent/null = never; no schema bump; old JSON and backups decode nil; expired identities stay listed and editable.
- Contracts/Protocols: `contracts/api.md`; `POST/PUT /v1/identities` accept `expires_in`; `POST /v1/identities/{id}/rotate`; list returns nullable `expires_at` and `expired`.
- Proof Signals: API tests for create/update/rotate/enforcement, CLI tests, UI expiry-helper tests, compatibility roundtrips, full race/build gates.
- Out of Scope: `last_used_at`, auto-deletion, root rotation, per-token scopes, configurable default TTL, hash changes.

## Phase 1: Domain and Compatibility

Goal: make expiry a first-class identity property without changing the storage schema.

- [x] T1.1 Add optional expiry to the identity model — `ExpiresAt *time.Time`, expiry helpers and validation (default 90 days, max 10 years, `0` = never). Touches: internal/authz/authz.go, internal/authz/authz_test.go
      Proof: test internal/authz/authz_test.go TestIdentityExpiry
- [x] T1.2 Prove legacy and store compatibility — old JSON without `expires_at` decodes nil and roundtrips through bbolt and the Raft FSM. Touches: internal/authz/authztest/storetest.go, internal/store/bbolt/export_test.go
      Proof: test internal/store/bbolt/export_test.go TestExportImportDocument

## Phase 2: API and Enforcement

Goal: expose lifecycle operations and fail closed on expired tokens.

- [x] T2.1 Add create/update/rotate expiry behavior — parse `expires_in`, return `expires_at`/`expired`, refuse root rotation, keep `expires_in` optional on update, audit `identity_rotate`. Touches: internal/api/identities.go, internal/api/router.go
      Proof: test internal/api/identities_test.go TestIdentityExpiryLifecycle
- [x] T2.2 Enforce expiry at authentication — expired tokens return `401`, emit `auth_expired` deny, and do not authorize; perpetual and fresh tokens still work; role matrix and audit assertions. Touches: internal/api/auth.go, internal/api/identities_test.go
      Proof: test internal/api/identities_test.go TestExpiredIdentityRejected

## Phase 3: Clients and UI

Goal: make the lifecycle usable from the CLI and Access page.

- [x] T3.1 Add client methods and CLI flags — `--expires-in`/`--no-expiry` on create, expiry in list output, `token rotate`, request/response tests. Touches: internal/client/identity.go, internal/client/client_test.go, internal/client/identity_test.go, cmd/ans/token.go, cmd/ans/cli_test.go
      Proof: test cmd/ans/cli_test.go TestCLITokenLifecycle
- [x] T3.2 Add Access UI lifecycle — expiry select on create/edit, `never`/expired/soon badge, rotate confirm and one-time token panel; expiry-label helper tests. Touches: ui/src/api.ts, ui/src/pages/Access.tsx, ui/src/format.ts, ui/src/format.test.ts, ui/src/api.test.ts
      Proof: test ui/src/format.test.ts expiryLabel

## Phase 4: Documentation and Validation

Goal: prove the whole lifecycle and leave the feature reviewable.

- [x] T4.1 Document token expiry and rotation — API/CLI behavior, default/perpetual semantics, rotation and compatibility. Touches: docs/auth.md, docs/runbook.md
      Proof: docs docs/auth.md expires_in
- [x] T4.2 Run lifecycle gates — API/CLI/UI tests, a live create/expire/rotate drill, legacy identity check, and `go test -race`/`npm run build`. Touches: test/token-lifecycle/drill.sh, REPOSITORY_MAP.md
      Proof: chore test/token-lifecycle/drill.sh

## Acceptance Coverage

- AC-001 -> T2.1, T4.2
- AC-002 -> T2.2, T4.2
- AC-003 -> T2.1, T2.2, T4.2
- AC-004 -> T3.1, T4.2
- AC-005 -> T3.2, T4.2
- AC-006 -> T1.2, T2.1, T4.2

## Notes

- Keep `expires_at` optional and additive; do not bump the store schema.
- Use the server clock (`Now`) for expiry checks so tests are deterministic.
- Never return, log or audit a token value; only create/rotate responses include it.
- Expired identities remain visible so an admin can extend or rotate them.

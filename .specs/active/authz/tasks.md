# Anchor Safe: Scoped Token Authorization Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/auth.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: any AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/authz | T1.1, T1.2 |
| internal/store/bbolt | T1.3 |
| internal/store/raft | T1.4, T1.5 |
| internal/api | T2.1, T2.2, T2.3, T2.4, T2.5 |
| internal/audit | T2.5 |
| internal/client | T3.1 |
| cmd/ans | T3.2 |
| cmd/ans-backend | T3.3 |
| CONSTITUTION.md, docs | T4.1 |
| tests | T4.2, T4.3 |

## Implementation Context

- MVP Goal: root admin + one scoped viewer enforced on list/reveal/write, plus token create/revoke.
- Acceptance Boundaries: `AC-001`..`AC-007`, `AC-009`, `AC-010`, `AC-012` first; resolve/CLI/regression in later phases.
- Roles: root and `admin` bypass bindings; `viewer` = list/read/reveal bound projects; `editor` adds write/delete; no binding = invisible.
- Tokens: opaque random secret, shown once; store only SHA-256 hex; lookup by hash; revocation is a delete and takes effect immediately.
- Root: comes from config, never persisted, never returned, cannot be deleted (`400`).
- Replication: identities live in the Raft FSM (plaintext, hashes only), snapshot schema 2; schema 1 restores with an empty registry. bbolt implements the same contract for single-node mode.
- Errors: `unauthenticated` 401, `forbidden` 403 (resolve adds `details.forbidden`), `invalid_argument` 400, `not_found` 404, `not_ready` 503.
- Enforcement: one `Authorizer` called by each handler, deny by default; listing is filtered; resolve is all-or-nothing.
- Audit: `caller` = identity name, `caller_id` = id or `root`; denied requests emit `decision: deny`; no token or hash.
- Proof Signals: `go test -race ./internal/authz/... ./internal/api/... ./internal/store/...`, endpoint × role matrix, Raft failover identity test, CLI transcript.
- Out of Scope: OIDC, groups, per-field ACL, expiry/rotation, UI.

## Phase 1: Identity Core and Persistence

Goal: model, tokens and replicated identity storage without HTTP.

- [x] T1.1 Implement the authz package: `Identity`, `Role`, bindings validation, effective role, token generation, SHA-256 hashing and the `Authorizer`. Touches: internal/authz/authz.go, internal/authz/authz_test.go
      Proof: code internal/authz/authz.go RootPrincipal
      Proof: test internal/authz/authz_test.go TestPrincipalDecisions
- [x] T1.2 Define the identity store contract and an in-memory implementation for tests. Touches: internal/authz/store.go, internal/authz/authztest/storetest.go, internal/authz/authztest/storetest_test.go
      Proof: code internal/authz/authztest/storetest.go Run
      Proof: test internal/authz/authztest/storetest_test.go TestMemoryStoreContract
- [x] T1.3 Implement the identity store in the bbolt adapter and pass the shared contract suite. Touches: internal/store/bbolt/identity.go, internal/store/bbolt/identity_test.go
      Proof: code internal/store/bbolt/identity.go PutIdentity
      Proof: test internal/store/bbolt/identity_test.go TestIdentityStoreContract
- [x] T1.4 Add identity commands and the `identities` bucket to the Raft FSM, and bump the snapshot schema to 2 with schema-1 restore. Touches: internal/store/raft/identity.go, internal/store/raft/fsm.go, internal/store/raft/snapshot.go, internal/store/raft/identity_test.go, internal/store/raft/snapshot_test.go
      Proof: code internal/store/raft/identity.go applyPutIdentity
      Proof: test internal/store/raft/identity_test.go TestSnapshotCarriesIdentities
- [x] T1.5 Implement the identity store on the Raft adapter and pass the shared contract suite against a cluster. Touches: internal/store/raft/store.go, internal/store/raft/identity_store_test.go
      Proof: code internal/store/raft/store.go PutIdentity
      Proof: test internal/store/raft/identity_store_test.go TestRaftIdentityStoreContract

## Phase 2: API Enforcement

Goal: every endpoint resolves an identity and enforces the role matrix.

- [x] T2.1 Replace the single-token middleware with identity resolution: root from config, scoped tokens by hash, 401 on unknown or revoked, identity in the request context. Touches: internal/api/auth.go, internal/api/middleware.go, internal/api/auth_test.go
      Proof: code internal/api/auth.go authenticate
      Proof: test internal/api/auth_test.go TestAuthenticationResolvesRootAndScoped
- [x] T2.2 Add the authorizer and apply it to project list filtering, project read, field read, write and delete, returning 403 when the role is missing. Touches: internal/api/authorize.go, internal/api/handlers.go, internal/api/errors.go, internal/api/authorize_test.go
      Proof: code internal/api/authorize.go requireView
      Proof: test internal/api/authorize_test.go TestViewerScope
- [x] T2.3 Enforce authorization in batch resolve with an all-or-nothing 403 and `details.forbidden`. Touches: internal/api/handlers.go, internal/api/resolve_auth_test.go
      Proof: code internal/api/handlers.go resolve
      Proof: test internal/api/resolve_auth_test.go TestResolveAuthorizationAllOrNothing
- [x] T2.4 Add `GET /v1/me` and admin identity CRUD, including one-time token reveal and root-delete rejection. Touches: internal/api/me.go, internal/api/identities.go, internal/api/router.go, internal/api/identities_test.go
      Proof: code internal/api/identities.go createIdentity
      Proof: test internal/api/identities_test.go TestIdentityCRUD
- [x] T2.5 Attribute audit events to the identity and emit deny decisions without tokens or values. Touches: internal/api/handlers.go, internal/audit/audit.go, internal/audit/audit_test.go, internal/api/audit_identity_test.go
      Proof: code internal/audit/audit.go Event
      Proof: test internal/api/audit_identity_test.go TestAuditAttributesAllowedRequests

## Phase 3: Client and CLI

Goal: make scoped tokens usable without curl.

- [x] T3.1 Add client methods for `/v1/me` and identity CRUD with typed errors. Touches: internal/client/identity.go, internal/client/identity_test.go
      Proof: code internal/client/identity.go CreateIdentity
      Proof: test internal/client/identity_test.go TestIdentityClient
- [x] T3.2 Add `ans token create|list|revoke` and register them. Touches: cmd/ans/token.go, cmd/ans/token_test.go, cmd/ans/main.go
      Proof: code cmd/ans/token.go newTokenCreateCommand
      Proof: test cmd/ans/token_test.go TestTokenCreate
- [x] T3.3 Wire the backend: choose the identity store for Raft or bbolt, inject the authorizer, keep the root token from config. Touches: cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/main.go run

## Phase 4: Governance and Validation

Goal: align the constitution, document the model, and prove the matrix.

- [x] T4.1 Amend the constitution and document the identity model, role matrix and upgrade order. Touches: CONSTITUTION.md, .speckeep/constitution.summary.md, docs/auth.md, docs/runbook.md, README.md
      Proof: docs docs/auth.md
      Proof: docs CONSTITUTION.md
- [x] T4.2 Add the endpoint × role matrix test and the Raft identity failover/restart test. Touches: internal/api/matrix_test.go, internal/store/raft/identity_failover_test.go
      Proof: test internal/api/matrix_test.go TestEndpointRoleMatrix
      Proof: test internal/store/raft/identity_failover_test.go TestIdentitySurvivesFailover
- [x] T4.3 Run the full suite and the existing CLI/API/filter tests with the root token; fix regressions. Touches: Makefile
      Proof: chore Makefile

## Acceptance Coverage

- AC-001 -> T1.1, T2.1, T2.4
- AC-002 -> T1.1, T2.1
- AC-003 -> T1.1, T2.2, T4.2
- AC-004 -> T2.2, T4.2
- AC-005 -> T2.2, T2.4, T4.2
- AC-006 -> T2.4, T3.1
- AC-007 -> T1.3, T1.4, T2.1, T4.2
- AC-008 -> T2.3
- AC-009 -> T2.4, T3.1
- AC-010 -> T2.5
- AC-011 -> T3.2
- AC-012 -> T1.4, T1.5, T4.2
- AC-013 -> T4.3

## Notes

- `store.Store` is unchanged; identities are a separate interface in `internal/authz`.
- The root token must work before any identity exists; test that path first.
- Identity management must not be used during a rolling upgrade; the runbook records the order.
- Deny-by-default: a new endpoint without an authorizer call is a defect, caught by the matrix test.

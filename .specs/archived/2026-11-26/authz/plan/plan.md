# Anchor Safe: Scoped Token Authorization Plan

## Phase Contract

Inputs: `spec.md`, constitution. Outputs: `plan.md`, `data-model.md`, `contracts/auth.md`. Stop if: intent cannot be implemented without inventing requirements — not the case.

## Goal

Add a small identity layer: the configured token stays the root admin, scoped tokens live in replicated state, every `/v1` handler asks one authorizer before touching data, and an admin API/CLI manages tokens. The existing CLI and Argo plugin keep working with the root token.

## MVP Slice

- Root credential plus one scoped viewer, enforced on list/reveal/write (`AC-001`..`AC-003`).
- Identity creation and revocation through the API (`AC-006`, `AC-007`); `/v1/me` and the CLI follow.

## First Validation Path

```bash
go test -race ./internal/authz/... ./internal/api/... ./internal/store/...
# root creates alice/viewer(payments); alice lists only payments, reveal ok, write 403
ans --token "$ALICE" projects
```

## Scope

- `internal/authz` package: identity model, roles, token hashing, authorizer.
- Identity persistence in both store adapters and in the Raft FSM/snapshot.
- API middleware, per-handler checks, `/v1/me`, identity CRUD.
- CLI token commands.
- Audit identity attribution.
- Constitution amendment for the identity model.

## Performance Budget

- Authorization adds under 1 ms per request and a 1,000-identity list stays under 1 ms on a local store.
- No extra network round trip: identity lookups use the local replicated state.

## Implementation Surfaces

- `internal/authz` — new: `Identity`, `Role`, `Store` interface, token generate/hash, `Authorizer`.
- `internal/store/raft` — new FSM bucket and commands for identities; snapshot schema; adapter implements the identity store.
- `internal/store/bbolt` — identity bucket and methods for the single-node path.
- `internal/api` — auth middleware, authorizer wiring, `/v1/me`, `/v1/identities`, 403 error code, handler checks.
- `internal/client` — `Me`, `ListIdentities`, `CreateIdentity`, `UpdateIdentity`, `DeleteIdentity`.
- `cmd/ans` — `token create|list|revoke`.
- `cmd/ans-backend` — wire the identity store and authorizer.
- `CONSTITUTION.md`, `docs/auth.md`, `docs/runbook.md`, `README.md`.

## Bootstrapping Surfaces

- No authz package exists; both store adapters gain a new persistence concern.
- The API resolves identities instead of the single token, and Raft snapshots must carry them from the first release that writes them.

## Architecture Impact

- Data path unchanged; authorization is a pre-handler decision plus list filtering.
- Raft log and snapshots gain plaintext identity commands; token material is stored hashed.
- Upgrades: old binaries do not understand identity commands, so manage identities only after all pods run the new version; the API grows three endpoints and one error code.

## Acceptance Approach

- AC-001 -> root identity from config, no delete path; test root calls admin endpoints.
- AC-002 -> middleware table test: missing, malformed, unknown, revoked.
- AC-003 -> alice viewer: list filter, reveal 200, other project 403, write 403.
- AC-004 -> editor writes/deletes in the bound project and gets 403 elsewhere.
- AC-005 -> scoped admin does everything the root does, and can be revoked.
- AC-006 -> creation response vs listing: token once, metadata after.
- AC-007 -> revoke then call each node; 401 on all, also after failover.
- AC-008 -> resolve with mixed refs: 403, `forbidden` list, no values.
- AC-009 -> `/v1/me` for root, viewer, admin.
- AC-010 -> audit lines for allow and deny name the identity, no token or value.
- AC-011 -> CLI create/list/revoke transcript and a call with the new token.
- AC-012 -> create and revoke before a leader change; assert after failover and restart.
- AC-013 -> existing API/CLI/filter suites run unchanged with the root token.

## Data and Contracts

- `data-model.md`: required — identity record, snapshot schema 2, new FSM commands.
- `contracts/auth.md`: required — authentication, `/v1/me`, identity CRUD, role matrix, 403.
- Existing endpoints keep their shapes; only 401/403 semantics and list filtering are added, and schema 1 restores with an empty identity set.

## Implementation Strategy

- DEC-001 Root credential in configuration, never in replicated state
  Why: it is the break-glass admin and cannot be locked out by an API call or a lost cluster.
  Tradeoff: rotation means changing configuration and restarting; the root is all-powerful.
  Affects: `internal/config`, `internal/api`.
  Validation: AC-001, AC-013.

- DEC-002 Identities replicated through the Raft FSM
  Why: a failover must not change who can read what; local files would diverge.
  Tradeoff: new commands and snapshot schema 2; identity records are plaintext on every node.
  Affects: `internal/store/raft`, `data-model.md`.
  Validation: AC-012.

- DEC-003 A separate identity store interface implemented by both adapters
  Why: the bbolt single-node path must enforce exactly the same rules; the authz package stays independent of Raft.
  Tradeoff: two adapters to keep in sync, covered by one contract test.
  Affects: `internal/authz`, `internal/store/raft`, `internal/store/bbolt`.
  Validation: AC-003, AC-013.

- DEC-004 Coarse roles: per-project viewer/editor plus a global admin flag
  Why: the smallest model that answers "not everyone sees everything" and stays auditable.
  Tradeoff: no per-field rules, groups or inheritance; each binding is explicit.
  Affects: `internal/authz`, `contracts/auth.md`.
  Validation: AC-003..005.

- DEC-005 Opaque tokens, stored only as SHA-256 hashes, returned once
  Why: a readable token in the store is a leaked token; hashing makes list endpoints safe.
  Tradeoff: no lookup by prefix, no expiry; revocation is the only revocation control.
  Affects: `internal/authz`, `contracts/auth.md`.
  Validation: AC-006, AC-010.

- DEC-006 One authorizer called explicitly by each handler, deny by default
  Why: middleware alone cannot know the project or the required role for resolve; one reviewed function beats scattered checks.
  Tradeoff: every new handler must call it; a missing call is a bug covered by the endpoint test matrix.
  Affects: `internal/api`.
  Validation: AC-003..009.

- DEC-007 Batch resolve fails wholly on the first forbidden reference
  Why: partial results would leak or confuse the renderer; the backend already guarantees atomicity for missing refs.
  Tradeoff: one forbidden ref denies the whole render.
  Affects: `internal/api/resolve`.
  Validation: AC-008.

- DEC-008 Audit `caller` becomes the identity name with a stable id
  Why: access must be attributable to a person or service, not a token fingerprint.
  Tradeoff: existing dashboards keyed on fingerprint need an update; the field is additive.
  Affects: `internal/api`, `internal/audit`.
  Validation: AC-010.

- DEC-009 Admin identity CRUD is API-first; CLI is a thin client
  Why: the UI and automation will use the API; the CLI must not own logic.
  Tradeoff: more endpoints to authenticate and test.
  Affects: `internal/api`, `internal/client`, `cmd/ans`.
  Validation: AC-011.

- DEC-010 Identity management requires a fully upgraded cluster
  Why: old FSM binaries do not understand identity commands, and a rolling write during an upgrade could diverge.
  Tradeoff: operators upgrade first, then create tokens; the root token works throughout.
  Affects: runbook, rollout notes.
  Validation: AC-012, rollout drill.

- DEC-011 No expiry or automatic rotation in this iteration
  Why: revocation covers the requirement; expiry adds clocks, refresh and storage semantics.
  Tradeoff: tokens live until revoked; operators rotate manually.
  Affects: spec non-goals, docs.
  Validation: none beyond AC-007.

- DEC-012 Constitution amendment before implementation
  Why: the current constitution defines a single shared token and no per-project authorization.
  Tradeoff: an explicit amendment is required before code merges.
  Affects: `CONSTITUTION.md`.
  Validation: constitution check passes.

## Incremental Delivery

### MVP (First Value)

- Authz package, identity store on both adapters, middleware + viewer checks, token create/revoke, `/v1/me`.
- Covers AC-001..AC-007, AC-009, AC-010, AC-012.

### Iterative Expansion

1. Resolve authorization and the `forbidden` list -> AC-008.
2. CLI token commands -> AC-011.
3. Existing suites, endpoint matrix, constitution amendment, docs and upgrade drill -> AC-013.

## Sequencing Notes

- Constitution amendment first: the auth model changes.
- Authz package and store contract before API wiring; the API only calls the interface.
- Root credential first, then both adapters before the CLI, so it works against compose and a cluster.

## Risks

- Lockout from a bug in the root path — root is configuration and has no delete endpoint; tested first.
- Fail-open on a handler that forgets the check — one authorizer and an endpoint-by-endpoint test matrix.
- Mixed-version cluster or a snapshot restore losing access — manage identities only after the upgrade; schema 1 restores empty and the root still works.
- Token leakage in logs or list responses — hash-only storage, one-time reveal, audit tests.
- bbolt and Raft adapters diverging — shared contract tests run against both.

## Rollout and Compatibility

- No forced migration: the root token keeps full access; scoped identities are additive.
- Upgrade the whole StatefulSet, then start identity management.
- Rotate the root by changing the chart Secret/env and restarting; scoped identities are unaffected.
- Monitoring: denied-request rate, identity count, 401/403 ratios.

## Validation

- `go test -race ./internal/authz/... ./internal/api/... ./internal/store/...`.
- Endpoint matrix: every route × (no token, unknown, viewer, editor, admin, root).
- Raft failover and bbolt contract tests for created and revoked identities.
- Existing API/CLI/filter suites with the root token.
- Covers AC-001..AC-013 and DEC-001..DEC-012.

## Constitution Compliance

- Requires an amendment: Principle IV currently states a single shared token and no per-project authorization. The plan keeps the single-tenant deployment and replaces the token sentence with scoped identities; the threat model gains "a caller holding a scoped token sees only bound projects".

# Argo CD Refresh on Secret Change — Plan

## Phase Contract

Inputs: `spec.md`, `data-model.md`, `contracts/api.md`, `contracts/events.md`.
Outputs: design, surfaces and rollout for field-level refresh.
Stop if: the reference index or Argo refresh contract is ambiguous.

## Goal

Register which Argo CD application/source uses which Anchor Safe field, map a
committed secret change to those applications, and request a hard refresh for
only them. The index is replicated and backed up; refresh is asynchronous,
fail-open and audited.

## MVP Slice

- One app with one field: registration, field change, hard refresh, audit.
- AC-001, AC-002, AC-004 must pass before expanding.

## First Validation Path

1. Start a fake Argo API and a real backend with the feature flag on.
2. Register two apps for different fields of one secret.
3. Change one field and assert only its app received `refresh=hard`.
4. Repeat with the same value and assert no call; delete the secret and assert
   both affected apps refresh; check audit has no value.

## Scope

- Backend store/Raft/backup index, registration API, change detector, refresh
  coordinator, Argo client, audit.
- Plugin ref collection/registration and chart/docs/e2e.
- Untouched: resolver grammar, annotation contract, multi-Argo, UI.

## Performance Budget

- Secret write path: no synchronous Argo call; index update is one local/Raft
  transaction.
- Field lookup: direct key lookup; no full index scan.
- Refresh: 10s debounce per app, bounded concurrency 4, timeout 30s.
- Startup and leader-change reconciliation: staggered, rate-limited, leader only;
  no unbounded burst.

## Implementation Surfaces

- `internal/store` — additive `ReferenceStore` and models; existing `Store`
  unchanged.
- `internal/store/bbolt`, `internal/store/raft` — new buckets/commands/snapshot
  and backup sections; existing project/secret layout unchanged.
- `internal/api` — registration route, write-change hooks and audit fields.
- `internal/resolve`, `internal/client`, `cmd/ans/generate.go` — collect and
  register refs.
- `internal/refresh` — new module for coordinator, Argo client and audit emit.
- `internal/config`, `cmd/ans-backend`, `deploy/helm` — feature config/token.
- `docs`, `test/e2e-kind`, `Makefile` — operations and proof.

## Bootstrapping Surfaces

- New `internal/refresh` package and `internal/refresh/module-context/context.md`.
- New `app_refs`/`field_refs` buckets and `put_app_refs`/`delete_app_refs`
  commands; additive `ReferenceStore` interface.
- New `POST /v1/applications/refs` route and `argo_refresh` audit fields.

## Architecture Impact

- Additive store/backup data; schema 3 remains valid because refs are optional
  and derivative.
- Raft commands are deterministic and carry no plaintext.
- Plugin registration is best-effort; rendering still succeeds if the index is
  unavailable.
- Argo token is a new security boundary; scope is `applications, get, */*`.

## Acceptance Approach

- AC-001 -> index/registration tests (T1.x, T2.x).
- AC-002 -> change detector + fake Argo (T3.1, T3.5).
- AC-003 -> delete mapping + 404 cleanup (T1.2, T3.1, T3.2).
- AC-004 -> Argo client + audit final (T3.3, T3.4).
- AC-005 -> failure/retry/startup (T3.2, T3.5).
- AC-006 -> multi-source/unresolved/backup (T1.4, T2.2, T2.3).
- AC-007 -> config/compat (T4.1, T4.5).

## Data and Contracts

- `data-model.md`: app/source refs, field reverse index, backup shape.
- `contracts/api.md`: registration endpoint and config.
- `contracts/events.md`: `argo_refresh` audit event.
- Old backups without refs restore with an empty index; applications repopulate
  on next render.

## Implementation Strategy

- DEC-001 field-level index. Why: precise targeting and frequent updates.
  Tradeoff: more index writes. Affects store/API. Validation: field lookup test.
- DEC-002 persistent index. Why: restart/backup targeting. Tradeoff: store and
  backup changes. Validation: round-trip.
- DEC-003 plugin registration on every render. Why: refs live in values/output,
  not config. Tradeoff: one best-effort call. Validation: registration tests.
- DEC-004 same-value skip. Why: avoid refresh storms. Tradeoff: old read.
  Validation: no-call test.
- DEC-005 in-memory queue + startup/leader-change reconciliation. Why: simpler
  than outbox. Tradeoff: crash loses pending work; the next startup or leader
  pass covers. Validation: restart and leadership tests.
- DEC-006 hard refresh. Why: normal may reuse cache. Tradeoff: Argo re-render
  cost. Validation: request assertion.
- DEC-007 one Argo, token all apps. Why: current deployment. Tradeoff: not
  multi-tenant. Validation: config test.
- DEC-008 final-result audit. Why: bounded audit volume. Tradeoff: retries not
  individually visible. Validation: one-event assertion.
- DEC-009 delete refresh. Why: stale state must fail loudly. Tradeoff: extra
  refresh. Validation: deletion test.
- DEC-010 bootstrap by one-time refresh. Why: empty index after upgrade.
  Tradeoff: manual/one-time load. Validation: bootstrap test/doc.

## Incremental Delivery

### MVP

- Index + registration + field change + one-app refresh + audit.
- AC-001, AC-002, AC-004.

### Iterative Expansion

- Secret/project deletion, multi-source, startup reconciliation, e2e.
- AC-003, AC-005, AC-006, AC-007.

## Sequencing Notes

1. Store/backup index before API/plugin registration.
2. Registration before change detection.
3. Change detector before coordinator/Argo client.
4. Audit before e2e; feature flag stays off until tests pass.

## Risks

- Raft index write volume.
  Mitigation: write only on ref changes; debounce refresh, not registration.
- Stale index after app deletion or migration.
  Mitigation: 404 cleanup, empty-ref clear, startup/leader reconciliation.
- Argo API load from frequent rotations.
  Mitigation: field-level targeting, 10s debounce, concurrency/rate limits.
- Secret write latency.
  Mitigation: index update local/async; refresh never in the write path.
- Security: broad Argo token.
  Mitigation: get-only token, no sync/admin, fixed URL, audit.

## Rollout and Compatibility

- Feature flag `ANS_ARGOCD_REFRESH_ENABLED=false` by default.
- Create scoped Argo token Secret; enable with URL/app namespace/debounce.
- Populate an empty index with a one-time hard refresh of ans applications (or
  their next render) before relying on the first secret change.
- Existing APIs, schema validation, backups and resolver grammar remain
  compatible; refs are optional additive data.
- Monitor audit, refresh failures and Argo API latency; tune debounce.

## Validation

- Store/backup round-trip and multi-source tests.
- Registration and empty/unresolved ref tests.
- Same-value skip, affected-only, delete and 404 cleanup.
- Fake-Argo retry/fail-open and startup reconciliation.
- Audit no-value assertion.
- Kind e2e: change secret -> hard refresh -> sync.
- `go test -race ./...`, `go vet ./...`, `helm lint`.

## Constitution Compliance

- no conflicts: values stay out of Git/logs/audit, index is metadata, fail-open
  refresh never weakens the write path, Argo token is scoped and audited.

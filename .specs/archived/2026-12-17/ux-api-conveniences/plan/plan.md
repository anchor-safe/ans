# 0.8.0 UX and API conveniences Plan

## Goal

Extend the existing UI and `/v1` contract without changing storage buckets, encryption or backup schema. UI-only conveniences reuse existing metadata/reveal endpoints; additive endpoints cover generic usage registration/lookup (Argo/Ansible/GitLab/other), value-free checks and same-project copy. Release metadata moves to 0.8.0 in the final phase.

## MVP Slice

- Generic usage model + registration/lookup/CLI/UI, copy reference/path, Copy JSON/.env/YAML, audit deep link, `POST /v1/check` + `ans check` satisfy AC-001, AC-003, AC-004, AC-005, AC-006 first.
- Quick open (AC-002), server-side copy/promote (AC-007) and version bump (AC-008) follow in the same package.

## First Validation Path

- Run targeted Go tests for store/refindex, usage/refs/check/copy handlers, client and CLI; Vitest for formats/components; then `make verify`, `make ui-check`, `make helm-lint`, `test/helm/plugin-token-bootstrap.sh`; grep release metadata for 0.8.0.

## Scope

- UI: `SecretDetail`, `SecretForm`, `SecretFieldsEditor`, `Layout` quick open, `Audit`, new pure helpers/components/tests, docs.
- API/CLI: additive routes/handlers in `internal/api`; client methods and `ans check`/`ans usage register`; additive audit source fields in `internal/audit`; additive fields in `store.AppRef` and validation/key compatibility; no new buckets or storage schema migration.
- Release metadata: Helm/plugin/test defaults and docs examples; no tag, push, or production repo edits.

## Performance Budget

- Quick open uses metadata endpoints only and caps rendered results; `POST /v1/check` reuses the existing single-read per project resolve path and 256-ref limit. None of the features adds a hot-path allocation or storage migration.

## Implementation Surfaces

- `internal/api/applications.go` (usage lookup and legacy registration), `internal/api/usages.go` (generic registration), `internal/api/handlers.go`, `internal/api/check.go`, `internal/api/secrets.go`, `internal/api/router.go`, `internal/client/client.go`, `internal/client/client_test.go`, `cmd/ans/check.go`, `cmd/ans/check_test.go`, `cmd/ans/usage.go`, `cmd/ans/usage_test.go`, `cmd/ans/main.go`, `internal/audit/audit.go`, `internal/audit/audit_test.go`, `internal/store/store.go`, `internal/store/storetest/refs.go`, `internal/store/refindex/refindex.go`.
- `ui/src/secretFormats.ts`, `ui/src/api.ts`, `ui/src/components/SecretDetail.tsx`, `ui/src/components/SecretForm.tsx`, `ui/src/components/SecretFieldsEditor.tsx`, `ui/src/components/QuickOpen.tsx`, `ui/src/components/SecretUsage.tsx`, `ui/src/components/SecretCopyDialog.tsx`, `ui/src/pages/Audit.tsx`, `ui/src/components/Layout.tsx`, `ui/src/pages/Environment.tsx`, `ui/src/components/icons.tsx`, `ui/src/hooks/useUnsavedChanges.ts`, `ui/src/audit.ts`.
- Tests: `internal/audit/audit_test.go`, `internal/api/applications_test.go`, `internal/api/usages_test.go`, `internal/api/check_test.go`, `internal/api/secret_copy_test.go`, `internal/client/client_test.go`, `cmd/ans/check_test.go`, `cmd/ans/usage_test.go`, `internal/store/storetest/refs.go`, `ui/src/api.test.ts`, `ui/src/secretFormats.test.ts`, `ui/src/audit.test.ts`, `ui/src/components/SecretDetail.test.ts`, `ui/src/components/SecretFieldsEditor.test.ts`, `ui/src/components/SecretForm.test.ts`, `ui/src/components/QuickOpen.test.ts`, `ui/src/components/SecretUsage.test.ts`, `ui/src/components/SecretCopyDialog.test.ts`, `ui/src/components/Layout.test.ts`, `ui/src/pages/Audit.test.ts`, `ui/src/pages/EnvironmentFlow.test.ts`.
- Release metadata: `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/helm/values-production.example.yaml`, `deploy/plugin/versions.env`, Helm and e2e test defaults, `docs/ui.md`, `docs/runbook.md`, `docs/argo.md`, `docs/quickstart.md`, `docs/raft.md`, `docs/release.md`, `README.md`, `examples/gitlab-ci/README.md`, `examples/gitlab-ci/Dockerfile`, `examples/ansible/README.md`.

## Bootstrapping Surfaces

- `ui/src/secretFormats.ts`, `ui/src/components/QuickOpen.tsx`, `cmd/ans/check.go`, `cmd/ans/usage.go` and `internal/api/usages.go` are small new surfaces; no new packages or runtime dependencies are added.

## Architecture Impact

- No new bucket/backup schema: generic usages extend `store.AppRef` JSON with `kind`, `owner`, `registered_by`; existing records without `kind` read as `argocd`. Keys for legacy/argocd keep the old 4-part form; non-argocd keys are prefixed by kind to avoid collisions while sharing `app_refs`/`field_refs`.
- Audit JSON gains optional source fields; copy uses existing `PutProjectWithAudit` within one project lock.
- API additions are backward-compatible. Existing resolve/reveal and `/v1/applications/refs` semantics remain unchanged; `POST /v1/check` shares validation/authorization/read logic with resolve but suppresses values.

## Data and Contracts

- Data model: no store schema or migration change; `store.AppRef` adds optional usage metadata; `audit.Event` adds optional source scope fields.
- Contracts: see `contracts/api.md` for refs/usage registration, check and copy boundaries; existing API error envelope/status rules apply.
- Audit operations added: `usage_register`, `check`, `secret_copy`; copy event carries source and target scope.

## Implementation Strategy

- DEC-001 Quick open builds its index from `GET /v1/projects` plus `GET /v1/projects/{p}` on open, not a new search endpoint.
  Why: it reuses exact visibility filtering and returns names only. Tradeoff: extra metadata requests on open; acceptable for small/medium installations and never touches reveal endpoints.
- DEC-002 Secret copy is same-project only, `POST .../copy`, with `target_env`, `target_secret`, `overwrite` default false and one project lock.
  Why: atomic mutation + atomic audit via existing store; avoids unverified cross-project encryption writes. Tradeoff: cross-project promotion deferred.
- DEC-003 `POST /v1/check` is separate from resolve and shares its validation/authorization/read core; audit op is `check`.
  Why: avoids a response mode flag on resolve and makes value-free CI usage explicit. Tradeoff: one more route and client method; `ans check` reads refs args or collects refs from stdin.
- DEC-004 Reuse `AppRef`/refindex storage for generic usages with additive fields and a kind-prefixed key only for non-argocd records; legacy Argo registration keeps its request shape and key.
  Why: avoids a new storage bucket, Raft command family and backup schema migration while supporting Ansible/GitLab/other consumers. Tradeoff: API field names stay `app_namespace`/`source_*` internally; the generic `/v1/usages` contract and UI expose clear `kind/name/location/owner/registered_by` labels.
- DEC-005 Format conversion lives in a pure `secretFormats.ts` module; imports replace the editor draft, and dirty exit protection uses `beforeunload` plus capture-phase internal-link interception.
  Why: pure helpers are easy to test and keep plaintext local; no router migration required. Tradeoff: browser back is not blocked by the in-app hook (reload/close and link clicks are); documented as a known limitation.

## Incremental Delivery

### MVP

- Generic usage model/registration/refs/CLI/UI, copy helpers/import-export/audit link/check API+CLI (AC-001, AC-003, AC-004, AC-005, AC-006).

### Iterative Expansion

- Quick open (AC-002), server-side copy/promote + UI dialog (AC-007), release metadata 0.8.0 (AC-008).

## Sequencing Notes

- Extend `store.AppRef` and store tests before usage API/CLI/UI; backend endpoints and audit fields before client/UI panels; UI-only copy/search/format helpers can proceed in parallel once shared helpers exist.
- Version bump and docs last after behavior/API settle. No feature flag/migration needed.

## Risks

- Authorization leak in refs/usage/copy/dry-run: tests cover forbidden source/target, filtered refs, no values in check response/audit.
- Legacy Argo compatibility/key drift: tests cover old records without kind/registered_by, legacy registration update and non-argocd key separation.
- Stale or dirty UI state: copy request tokens and dirty guards are tested; no secret values enter storage/URL/console.
- Release drift: one task updates all 0.8.0 references and runs the repository checks.

## Rollout and Compatibility

- Additive API/audit/record fields and routes; older clients/backups remain readable. No schema/migration. New endpoints return normal errors on older backends.
- No special rollout handling; release tagging/push remains human-owned.

## Validation

- Go unit/API/store/client/CLI tests for usage, refs, check, copy, audit; Vitest for formats, quick open, secret detail, audit link, dirty guard, usage panel, copy dialog.
- Full `make verify`, `make ui-check`, `make helm-lint`, `test/helm/plugin-token-bootstrap.sh`; version grep for 0.8.0.

## Constitution Compliance

- no conflicts: no plaintext in Git/logs/audit/storage; values remain backend-authorized and fail closed.

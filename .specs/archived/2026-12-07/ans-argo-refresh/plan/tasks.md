# Argo CD Refresh on Secret Change Tasks

## Phase Contract

Inputs: `.specs/active/ans-argo-refresh/spec.md`, `plan.md`, `data-model.md`, `contracts/api.md`, `contracts/events.md`.
Outputs: ordered tasks with field-level index, registration, refresh queue, audit and deploy proof.
Stop if: a task lacks `Touches:`, an AC has no task, or the index/refresh contract is ambiguous.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/store/store.go | T1.1 |
| internal/store/storetest/storetest.go | T1.1, T2.3 |
| internal/store/storetest/refs.go | T1.1, T2.3 |
| internal/store/storetest/refs_test.go | T1.1, T2.3 |
| internal/store/refindex/refindex.go | T1.2, T1.3 |
| internal/store/bbolt/refs.go | T1.2, T2.3 |
| internal/store/bbolt/bbolt.go | T1.2 |
| internal/store/bbolt/export.go | T1.2, T1.4 |
| internal/store/bbolt/refs_test.go | T1.2, T2.3 |
| internal/store/raft/fsm.go | T1.3 |
| internal/store/raft/refs.go | T1.3, T2.3 |
| internal/store/raft/snapshot.go | T1.3, T1.4 |
| internal/store/raft/refs_test.go | T1.3, T2.3 |
| internal/backup/document.go | T1.4 |
| internal/backup/document_test.go | T1.4 |
| internal/api/applications.go | T2.1, T3.1 |
| internal/api/applications_test.go | T2.1, T2.3, T3.5 |
| internal/api/api_test.go | T3.1, T3.5 |
| internal/api/errors.go | T2.1 |
| internal/api/router.go | T2.1 |
| internal/api/handlers.go | T3.1 |
| internal/api/secrets.go | T3.1 |
| internal/api/projects.go | T3.1 |
| internal/api/changes.go | T3.1 |
| internal/api/changes_test.go | T3.1, T3.5 |
| internal/client/client.go | T2.2 |
| internal/resolve/resolve.go | T2.2 |
| cmd/ans/generate.go | T2.2 |
| cmd/ans/applications_test.go | T2.2, T2.3 |
| internal/refresh/refresh.go | T3.2, T3.3 |
| internal/refresh/refresh_test.go | T3.2, T3.5 |
| internal/refresh/coordinator.go | T3.2 |
| internal/refresh/argo.go | T3.3 |
| internal/refresh/audit.go | T3.4 |
| internal/audit/audit.go | T3.4 |
| internal/config/config.go | T4.1 |
| internal/config/config_test.go | T4.1 |
| cmd/ans-backend/main.go | T2.1, T4.1 |
| deploy/helm/values.yaml | T4.1 |
| deploy/helm/templates/backend-statefulset.yaml | T4.1 |
| README.md | T4.2 |
| docs/argo.md | T4.2 |
| docs/runbook.md | T4.2 |
| test/e2e-kind/run.sh | T4.3 |
| REPOSITORY_MAP.md | T4.4 |
| internal/module-context/context.md | T4.4 |
| internal/CONTEXT.md | T4.4 |
| cmd/module-context/context.md | T4.4 |
| cmd/CONTEXT.md | T4.4 |
| internal/store/raft/module-context/context.md | T4.4 |
| internal/store/raft/CONTEXT.md | T4.4 |
| ui/module-context/context.md | T4.4 |
| ui/CONTEXT.md | T4.4 |
| test/module-context/context.md | T4.4 |
| test/CONTEXT.md | T4.4 |
| internal/api/module-context/context.md | T4.4 |
| internal/store/module-context/context.md | T4.4 |
| internal/resolve/module-context/context.md | T4.4 |
| internal/generate/module-context/context.md | T4.4 |
| internal/client/module-context/context.md | T4.4 |
| internal/config/module-context/context.md | T4.4 |
| internal/audit/module-context/context.md | T4.4 |
| deploy/helm/module-context/context.md | T4.4 |
| deploy/plugin/module-context/context.md | T4.4 |
| internal/refresh/module-context/context.md | T4.4 |
| internal/refresh/module-context/changelog/ | T4.4 |
| internal/store/refindex/module-context/context.md | T4.4 |
| internal/store/refindex/module-context/changelog/ | T4.4 |
| internal/module-context/changelog/ | T4.4 |
| cmd/module-context/changelog/ | T4.4 |
| deploy/helm/module-context/changelog/ | T4.4 |
| Makefile | T4.5 |

## Implementation Context

- MVP Goal: field-level app reference index + automatic hard refresh of affected Argo applications after a secret change.
- Acceptance Boundaries: AC-001..AC-007.
- Key Rules: fail-open refresh (never fail the secret write); only affected apps; no secret values to Argo/audit/logs; one Argo instance; 10s debounce; feature flag off by default.
- Data/Domain Invariants: index is derivative metadata, replicated and backed up; refs replace atomically per app/source; empty refs clear; Argo 404 removes app entries; plaintext never enters index/audit/logs.
- Contracts/Protocols: `POST /v1/applications/refs`; `GET /api/v1/applications/{name}?refresh=hard`; `argo_refresh` audit event.
- Proof Signals: store/backup round-trip tests, registration/index tests, fake-Argo affected-only tests, same-value skip, failure/retry/startup tests, audit assertion, e2e refresh.
- Out of Scope: multiple Argo instances, persistent outbox, UI, sync for manual apps, inline render hooks, resolver grammar changes.
- DEC-001 field-level index (`project/secret#field`).
- DEC-002 index persisted in bbolt/Raft and backup/snapshot.
- DEC-003 plugin registers app/source/refs on every render, including empty/unresolved.
- DEC-004 same-value writes skip refresh.
- DEC-005 in-memory queue + startup reconciliation; no persistent outbox.
- DEC-006 `refresh=hard`, never `normal`.
- DEC-007 one Argo, token `applications, get, */*`, app namespace configurable.
- DEC-008 one audit event per app final result.
- DEC-009 delete secret/project refreshes consumers.
- DEC-010 bootstrap index with a one-time refresh of ans apps; no ongoing label-all.

## Phase 1: Foundation

Goal: establish the replicated reference index and its backup/snapshot shape.

- [x] T1.1 Add `AppRef`, source/app keys and the additive `ReferenceStore` interface; implement the in-memory `storetest` backend and contract tests. Touches: internal/store/store.go, internal/store/storetest/storetest.go, internal/store/storetest/refs.go, internal/store/storetest/refs_test.go
      Proof: test internal/store/storetest/refs_test.go TestMemoryReferences
- [x] T1.2 Implement bbolt `app_refs`/`field_refs` buckets, transactional upsert/diff/delete, field/secret/project lookups and export/import. Touches: internal/store/refindex/refindex.go, internal/store/bbolt/refs.go, internal/store/bbolt/bbolt.go, internal/store/bbolt/export.go, internal/store/bbolt/refs_test.go, internal/store/bbolt/export_test.go
      Proof: test internal/store/bbolt/refs_test.go TestReferenceStoreContract
- [x] T1.3 Implement Raft `put_app_refs`/`delete_app_refs` commands, deterministic FSM apply, Store adapter methods and snapshot inclusion. Touches: internal/store/refindex/refindex.go, internal/store/raft/fsm.go, internal/store/raft/refs.go, internal/store/raft/snapshot.go, internal/store/raft/refs_test.go, internal/store/raft/snapshot_test.go
      Proof: test internal/store/raft/refs_test.go TestReferenceStoreContract
- [x] T1.4 Extend the backup document with optional app refs, validate/round-trip them, and keep old schema-3 backups readable with an empty index. Touches: internal/backup/document.go, internal/backup/document_test.go, internal/store/bbolt/export_test.go, internal/store/raft/snapshot_test.go
      Proof: test internal/store/bbolt/export_test.go TestExportImportDocument

## Phase 2: Registration

Goal: let the CMP plugin report application/source refs and persist them.

- [x] T2.1 Add authenticated `POST /v1/applications/refs`, request validation, idempotent replace, empty-ref clearing and 503 when the reference store is disabled. Touches: internal/api/applications.go, internal/api/applications_test.go, internal/api/errors.go, internal/api/router.go, cmd/ans-backend/main.go
      Proof: test internal/api/applications_test.go TestRegisterApplicationRefs
- [x] T2.2 Expose reference collection in `internal/resolve`, call the registration endpoint from `ans generate` with Argo app/source identity, and register even when resolution/Helm fails or refs are empty. Touches: internal/resolve/resolve.go, internal/client/client.go, cmd/ans/generate.go, cmd/ans/applications_test.go
      Proof: test cmd/ans/applications_test.go TestGenerateRegistersApplicationRefs
- [x] T2.3 Prove registration, ref diffing, multi-source independence, empty clearing and index backup round-trip. Touches: internal/api/applications_test.go, cmd/ans/applications_test.go, internal/store/storetest/refs_test.go, internal/store/bbolt/refs_test.go, internal/store/raft/refs_test.go, internal/backup/document_test.go
      Proof: test cmd/ans/applications_test.go TestGenerateRegistersBeforeResolveFailure

## Phase 3: Refresh Trigger

Goal: map secret writes to affected applications and perform audited hard refreshes.

- [x] T3.1 Detect successful field/secret/project writes, compare old/new values, skip equal writes and enqueue only the changed field/secret/project. Touches: internal/api/handlers.go, internal/api/secrets.go, internal/api/projects.go, internal/api/changes.go, internal/api/changes_test.go, internal/api/api_test.go
      Proof: test internal/api/changes_test.go TestChangeDetection
- [x] T3.2 Implement the refresh coordinator: index lookup, per-app 10s debounce/coalesce, bounded concurrency, retries, dirty-during-refresh handling, 404 cleanup and startup reconciliation. Touches: internal/refresh/refresh.go, internal/refresh/coordinator.go, internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestCoordinatorRefreshesOnlyAffected
- [x] T3.3 Implement the Argo API client with token/CA/app-namespace/timeout and `refresh=hard`; never send secret values. Touches: internal/refresh/argo.go, internal/refresh/refresh.go, internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestArgoClientRefresh
- [x] T3.4 Add additive audit application fields and emit one final `argo_refresh` event per app with trigger, decision and caller. Touches: internal/audit/audit.go, internal/refresh/audit.go, internal/api/applications.go
      Proof: test internal/refresh/refresh_test.go TestCoordinatorRefreshesOnlyAffected
- [x] T3.5 Prove affected-only refresh, same-value skip, secret/project deletion, 404 cleanup, failure/retry and startup reconciliation with a fake Argo server. Touches: internal/api/applications_test.go, internal/api/changes_test.go, internal/api/api_test.go, internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestCoordinatorStartupReconciliation

## Phase 4: Deploy and Validation

Goal: make the feature configurable, documented and proven end to end.

- [x] T4.1 Wire backend config/chart values for enable flag, Argo URL, token Secret, app namespace, debounce, concurrency, timeout and retries; keep disabled mode unchanged. Touches: internal/config/config.go, internal/config/config_test.go, cmd/ans-backend/main.go, deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml
      Proof: code internal/config/config.go ArgoConfig
- [x] T4.2 Document Argo token/RBAC, registration, hard refresh, debounce, startup reconciliation, bootstrap, audit and failure behavior; include the ApplicationSet label/bootstrap note and `ans.yaml` marker. Touches: README.md, docs/argo.md, docs/runbook.md
      Proof: docs docs/argo.md
- [x] T4.3 Extend the kind e2e: change a secret, observe only affected apps hard-refresh and sync, assert audit has no value. Touches: test/e2e-kind/run.sh
      Proof: code test/e2e-kind/run.sh
- [x] T4.4 Add `module-context/context.md` files, one changelog fragment per touched module, and update `REPOSITORY_MAP.md`. Touches: internal/module-context/context.md, internal/CONTEXT.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, internal/store/raft/CONTEXT.md, internal/store/refindex/module-context/context.md, internal/store/refindex/module-context/changelog/, internal/refresh/module-context/context.md, internal/refresh/module-context/changelog/, internal/resolve/module-context/context.md, internal/generate/module-context/context.md, internal/client/module-context/context.md, internal/config/module-context/context.md, internal/audit/module-context/context.md, cmd/module-context/context.md, cmd/CONTEXT.md, deploy/helm/module-context/context.md, deploy/plugin/module-context/context.md, ui/module-context/context.md, ui/CONTEXT.md, test/module-context/context.md, test/CONTEXT.md, internal/module-context/changelog/, cmd/module-context/changelog/, deploy/helm/module-context/changelog/, test/module-context/changelog/, REPOSITORY_MAP.md
      Proof: docs internal/refresh/module-context/context.md
- [x] T4.5 Add a focused `make test-refresh` target and run `go test -race ./...`, `go vet ./...`, `helm lint`, and the new tests. Touches: Makefile
      Proof: chore Makefile

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.3, T2.1, T2.2, T2.3
- AC-002 -> T2.3, T3.1, T3.5
- AC-003 -> T1.2, T3.1, T3.2, T3.5
- AC-004 -> T3.2, T3.3, T3.4, T3.5
- AC-005 -> T3.2, T3.5, T4.3
- AC-006 -> T1.4, T2.2, T2.3, T3.5
- AC-007 -> T4.1, T4.5

## Notes

- `ans generate` must collect refs before resolving values/output; otherwise a missing field cannot trigger a later refresh.
- Registration is best-effort: a registration failure must not fail the render, but it is logged/metricized.
- Startup and leader-change reconciliation is a staggered pass over `ListAppRefs`; only the Raft leader schedules it and the pass repeats after failover. No persistent queue.
- The `REFRESH=1` e2e creates a scoped Argo CD account token for the refresh client and asserts that the same token cannot sync.
- The working tree may contain unrelated docs/CI/skill changes from earlier work; keep this package's diff limited to the owned files and commit unrelated work separately.

## Audit Follow-ups (round 1)

- [x] T5.1 Start refresh reconciliation only after the HTTP API is listening and a Raft leader is available; retry/reconcile on leadership or startup, and avoid refreshing before the backend can serve resolves. Touches: cmd/ans-backend/main.go, internal/refresh/coordinator.go, internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestCoordinatorReconciliationWaitsForLeader
- [x] T5.2 Pass the configured Argo application namespace into the registration API instead of hardcoding `argocd`; cover a non-default namespace. Touches: internal/api/router.go, internal/api/applications.go, internal/api/applications_test.go, cmd/ans-backend/main.go
      Proof: test internal/api/applications_test.go TestRegisterApplicationRefsUsesConfiguredNamespace
- [x] T5.3 Verify the Argo refresh response/app condition and audit `error` when the app reports a comparison/render failure; add a fake response test. Touches: internal/refresh/argo.go, internal/refresh/coordinator.go, internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestArgoClientRefreshConditionError
- [x] T5.4 Run the `REFRESH=1` kind e2e in a kind-capable environment and record the command/proof; current evidence is code and syntax only. Touches: test/e2e-kind/run.sh
      Proof: command exit=0 REFRESH=1 REPO_PATH=. KEEP=1 test/e2e-kind/run.sh (kind + Argo CD; REPO_URL served locally)

Coverage: T5.1 -> AC-005; T5.2 -> AC-007; T5.3 -> AC-004; T5.4 -> AC-005.

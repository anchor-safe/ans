# Sync before hard refresh and handle operation conflict

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/refresh/module-context/context.md
Baseline: worktree:67f15e7dc84dc031

## Goal
Hard-refresh first (to force a fresh render and refresh Argo CD's revision-keyed manifest cache for ans values stored outside Git), sync and wait for completion, then hard-refresh again; handle `another operation is already in progress` with wait/retry; prepare release 0.7.6.
Out: changing sync body/RBAC, startup reconciliation sync behavior, or applying clusters.

## Acceptance Criteria
- AC-001 Given a real secret change with sync enabled, When the coordinator runs, Then it hard-refreshes first, syncs and waits for the terminal operation phase (bounded by `syncTimeout`), then hard-refreshes again, auditing `argo_refresh` and `argo_sync`; startup reconciliation still only refreshes and pre-sync refresh failure skips sync.
- AC-002 Given Argo CD sync returns HTTP 409 or HTTP 400 with message `another operation is already in progress`, When the client handles it, Then it waits for the running operation and retries sync once before the final refresh; Failed/Error phases return a sync error; other sync errors remain audited as errors.
- AC-003 Given the fix and version updates, When local checks run, Then they pass and chart/image/plugin/docs/test/production references point to 0.7.6 with production edits left uncommitted.

## Scope
- In: internal/refresh, internal/config, cmd, docs, README.md, deploy/helm, deploy/plugin, test, .speckeep/changelog, .specs/active/argo-sync-order
- Out: production repo commits, cluster apply, sync RBAC changes.

## Tasks
- [x] T1.1 Implement cache-safe refresh -> sync/wait -> refresh ordering, operation-in-progress retry, and `syncTimeout` config/Helm/env wiring. Touches: internal/refresh/argo.go, internal/refresh/refresh.go, internal/refresh/coordinator.go, internal/refresh/module-context/context.md, internal/config/config.go, internal/config/module-context/context.md, cmd/ans-backend/main.go, deploy/helm/templates/backend-statefulset.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/helm/module-context/context.md
      Proof: code internal/refresh/coordinator.go
- [x] T1.2 Update/add coordinator/config/Helm tests for refresh/sync/refresh order, sync wait, conflict handling, refresh errors, reconcile-only refresh and timeout env. Touches: internal/refresh/refresh_test.go, internal/config/config_test.go, test/helm/argocd-cross-namespace.sh
      Proof: test internal/refresh/refresh_test.go TestArgoClientSyncWaitsForCompletion
- [x] T2.1 Update docs for cache-safe refresh/sync/refresh order, wait/retry and syncTimeout. Touches: docs/argo.md, docs/runbook.md
      Proof: docs docs/argo.md
- [x] T2.2 Bump main repo release references to 0.7.6 and add changelogs for refresh/config/cmd/helm/plugin/test/root; update production values/README uncommitted. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/quickstart.md, docs/release.md, README.md, test/e2e-kind/raft.sh, test/e2e-kind/run.sh, test/helm/plugin-token-bootstrap.sh, internal/refresh/module-context/changelog/2026-12-16-160000-argo-sync-order.md, internal/config/module-context/changelog/2026-12-16-160005-argo-sync-order.md, cmd/module-context/changelog/2026-12-16-160006-argo-sync-order.md, deploy/helm/module-context/changelog/2026-12-16-160001-argo-sync-order.md, deploy/plugin/module-context/changelog/2026-12-16-160002-argo-sync-order.md, test/module-context/changelog/2026-12-16-160003-argo-sync-order.md, .speckeep/changelog/2026-12-16-160004-argo-sync-order.md, .specs/active/argo-sync-order/proof-prod-prep.log
      Proof: chore deploy/helm/Chart.yaml
- [x] T2.3 Run local verification and record proof log. Touches: .specs/active/argo-sync-order/proof-checks.log
      Proof: manual .specs/active/argo-sync-order/proof-checks.log

## Acceptance Coverage
- AC-001 -> T1.1, T1.2, T2.1
- AC-002 -> T1.1, T1.2, T2.1
- AC-003 -> T2.2, T2.3

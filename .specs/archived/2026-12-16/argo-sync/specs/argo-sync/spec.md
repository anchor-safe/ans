# Argo CD Sync After Refresh

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/refresh/module-context/context.md, internal/config/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: call Argo CD sync after a successful hard refresh on real secret changes, enabled by default; config/Helm option; docs/RBAC; release 0.7.4 references.
- Out of scope: syncing during startup reconciliation or leader failover, forcing prune/force/replace, changing Argo CD Application policies, applying production clusters.

## Goal

Secret changes apply without a manual Argo CD sync: the backend hard-refreshes affected Applications and then requests sync with ordinary apply semantics, while auto-sync policies keep working. Operators can disable sync with `argocd.refresh.sync=false`.

## Requirements

- RQ-001 Config exposes `argocd.refresh.sync` (default true), `ANS_ARGOCD_REFRESH_SYNC`, and `--argocd-refresh-sync`; Helm renders the env from `argocd.refresh.sync`.
- RQ-002 Coordinator calls hard refresh first (fresh render/comparison) and then POST sync for real change kinds only; skips spec sync when refresh fails or when `KindReconcile`; retries 5xx; treats 409 as already in progress.
- RQ-003 Sync uses `POST /api/v1/applications/{name}/sync?appNamespace=...` with no prune/force/replace and audits `argo_sync`; rotation/writes remain fail-open.
- RQ-004 Docs/RBAC require `applications, get` and `applications, sync`; production values/README/Argo RBAC ConfigMap are edited locally but not committed/applied.
- RQ-005 All release references bump to 0.7.4 and verification passes.

## Acceptance Criteria

### AC-001 Change applies via refresh then sync

- Given an Application registered with ans, when a field changes and refresh succeeds, then backend calls refresh then sync and audits `argo_refresh` and `argo_sync`; the target Secret updates via ordinary apply.
- Evidence: refresh/config/API tests and docs.

### AC-002 Reconciliation and failures do not mass-sync

- Given startup reconciliation, leader failover, refresh error, or sync error, when the coordinator runs, then reconcile never calls sync, refresh errors skip sync, 5xx retries, 409 is benign, and secret write stays fail-open.
- Evidence: coordinator tests.

### AC-003 Release 0.7.4 prepared

- Given implementation is ready, when checks and version search run, then chart/appVersion/ANS_VERSION/docs/tests/prod values use 0.7.4 and RBAC includes sync, with production repos left uncommitted.
- Evidence: proof logs.

## Context

- Existing refresh calls `GET /api/v1/applications/{name}?refresh=hard` only; Argo CD applies manifests only on sync.
- Live `nm-ai-python` is automated with prune/selfHeal, yet Secret changes were only applied after manual sync; `ans-refresh` currently has only `applications, get` RBAC.
- v0.7.3 tag exists, so this release is 0.7.4.

## Assumptions

- Sync is enabled by default when `argocd.refresh.enabled=true`; sync request uses default apply without prune/force/replace so existing Secrets update in place.
- Argo account token stays valid after adding `applications, sync`; one argocd-server restart reloads RBAC.

## Open Questions

- none

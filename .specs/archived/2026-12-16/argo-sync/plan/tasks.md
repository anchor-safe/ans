# Argo CD Sync After Refresh Tasks

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/config/config.go, config_test.go | T1.1, T1.2 |
| internal/refresh/refresh.go, argo.go, coordinator.go, audit.go, refresh_test.go | T2.1, T2.2, T4.1 |
| cmd/ans-backend/main.go | T3.1 |
| deploy/helm/values.yaml, templates/backend-statefulset.yaml, test/helm/argocd-cross-namespace.sh | T1.1, T4.1 |
| docs/argo.md, module contexts/changelogs | T4.2 |
| release/prod references | T5.1, T5.2, T5.3 |

## Implementation Context

- MVP Goal: default refresh→sync on real secret changes; reconcile remains refresh-only.
- Key Rules: no prune/force/replace; no sync on refresh failure/reconcile/failover; never roll back secret writes; no values in audit/logs.
- Contracts: config `argocd.refresh.sync` default true; audit ops `argo_refresh`/`argo_sync`; Argo RBAC needs `applications, sync`.
- Proof Signals: Go tests, UI check, helm lint, plugin bootstrap test, compose not affected, version grep.
- Out of Scope: cluster apply, Argo CD config changes beyond documented RBAC.

## Phase 1: Config and Helm

- [x] T1.1 Add `argocd.refresh.sync` (default true), env/flag wiring, redaction, and Helm env/value. Touches: internal/config/config.go, deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml
      Proof: code internal/config/config.go
- [x] T1.2 Add config tests for default true, env/flag overrides. Touches: internal/config/config_test.go
      Proof: test internal/config/config_test.go TestArgoConfigSyncDefaultAndOverrides

## Phase 2: Refresh + sync client

- [x] T2.1 Add `Syncer`/`ArgoClient.Sync` POST with apply-only body and error handling. Touches: internal/refresh/refresh.go, internal/refresh/argo.go
      Proof: code internal/refresh/argo.go
- [x] T2.2 Wire coordinator refresh→sync flow, skip reconcile/failures, retry 5xx, treat 409 benign, emit `argo_sync` audit. Touches: internal/refresh/coordinator.go, internal/refresh/audit.go
      Proof: code internal/refresh/coordinator.go

## Phase 3: Backend wiring

- [x] T3.1 Pass sync config into `refresh.Options` from `ans-backend`. Touches: cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/main.go

## Phase 4: Proof and docs

- [x] T4.1 Add/update refresh, client, config and Helm tests covering refresh→sync order, reconcile skip, failures, retries, 409 and env render. Touches: internal/refresh/refresh_test.go, internal/config/config_test.go, test/helm/argocd-cross-namespace.sh
      Proof: test internal/refresh/refresh_test.go
- [x] T4.2 Update docs/argo.md and module contexts/changelogs for sync behavior, RBAC, audit. Touches: docs/argo.md, docs/runbook.md, internal/refresh/module-context/context.md, internal/config/module-context/context.md, internal/audit/module-context/context.md, deploy/helm/module-context/context.md, internal/refresh/module-context/changelog/2026-12-16-120001-argo-sync.md, internal/config/module-context/changelog/2026-12-16-120002-argo-sync.md, internal/audit/module-context/changelog/2026-12-16-120003-argo-sync.md, cmd/module-context/changelog/2026-12-16-120004-argo-sync.md
      Proof: docs docs/argo.md

## Phase 5: 0.7.4 release prep

- [x] T5.1 Bump chart/appVersion/plugin/images/docs/e2e/test/prod version references to 0.7.4. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/quickstart.md, docs/release.md, README.md, test/e2e-kind/raft.sh, test/e2e-kind/run.sh, test/helm/plugin-token-bootstrap.sh, deploy/helm/module-context/changelog/2026-12-16-120006-argo-sync.md, deploy/plugin/module-context/changelog/2026-12-16-120007-argo-sync.md, test/module-context/changelog/2026-12-16-120008-argo-sync.md, .speckeep/changelog/2026-12-16-120009-argo-sync.md
      Proof: chore deploy/helm/Chart.yaml
- [x] T5.2 Update production ans values/README and Argo RBAC ConfigMap for 0.7.4 + sync, without committing or applying. Touches: .specs/active/argo-sync/proof-prod-prep.log
      Proof: manual .specs/active/argo-sync/proof-prod-prep.log
- [x] T5.3 Run local verification and record logs. Touches: .specs/active/argo-sync/proof-checks.log
      Proof: manual .specs/active/argo-sync/proof-checks.log

## Acceptance Coverage

- AC-001 -> T1.1, T2.1, T2.2, T3.1, T4.1, T4.2
- AC-002 -> T2.2, T4.1, T4.2
- AC-003 -> T5.1, T5.2, T5.3

## Notes

- `kube-additional-manifests` and `ARGOCD/argocd` are production repos; keep edits uncommitted/applied only by the human.

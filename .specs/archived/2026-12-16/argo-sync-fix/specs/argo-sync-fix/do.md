# Fix Argo CD sync request body

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/refresh/module-context/context.md
Baseline: worktree:6aa51561b3802911

## Goal
Make automatic Argo CD sync succeed by sending the required `name` (and `appNamespace`) in the sync request body, expose useful Argo error messages/operations, and prepare release 0.7.5.
Out: changing RBAC, sync order, or applying production clusters.

## Acceptance Criteria
- AC-001 Given a registered Application and a successful hard refresh, When the coordinator calls Argo CD sync, Then the POST body includes `name`/`appNamespace` and apply-only flags, so Argo CD 2.14 accepts it instead of returning 400.
- AC-002 Given Argo returns a non-2xx sync response, When the error is logged/audited, Then it identifies `argo sync HTTP ...` and includes Argo's bounded message while refresh errors remain `argo refresh ...`.
- AC-003 Given the fix and version updates, When local checks run, Then they pass and release references point to 0.7.5, with production values/README updated locally uncommitted.

## Scope
- In: internal/refresh, deploy/helm, deploy/plugin, docs, README.md, test, .speckeep/changelog, .specs/active/argo-sync-fix
- Out: kube-additional/ARGOCD commits, cluster apply, sync RBAC changes.

## Tasks
- [x] T1.1 Send required `name` and `appNamespace` in sync JSON body and decode Argo non-2xx messages with operation-aware `StatusError`. Touches: internal/refresh/argo.go, internal/refresh/refresh.go, internal/refresh/module-context/context.md
      Proof: code internal/refresh/argo.go
- [x] T1.2 Update/add client tests for sync body, method/path/auth, and sync error operation/message. Touches: internal/refresh/refresh_test.go
      Proof: test internal/refresh/refresh_test.go TestArgoClientSync
- [x] T2.1 Bump main repo release references to 0.7.5. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/quickstart.md, docs/release.md, README.md, test/e2e-kind/raft.sh, test/e2e-kind/run.sh, test/helm/plugin-token-bootstrap.sh
      Proof: chore deploy/helm/Chart.yaml
- [x] T2.2 Update production ans values/README to 0.7.5 uncommitted and add changelogs. Touches: .specs/active/argo-sync-fix/proof-prod-prep.log, internal/refresh/module-context/changelog/2026-12-16-150000-argo-sync-fix.md, deploy/helm/module-context/changelog/2026-12-16-150001-argo-sync-fix.md, deploy/plugin/module-context/changelog/2026-12-16-150002-argo-sync-fix.md, test/module-context/changelog/2026-12-16-150003-argo-sync-fix.md, .speckeep/changelog/2026-12-16-150004-argo-sync-fix.md
      Proof: manual .specs/active/argo-sync-fix/proof-prod-prep.log
- [x] T2.3 Run local verification and record proof log. Touches: .specs/active/argo-sync-fix/proof-checks.log
      Proof: manual .specs/active/argo-sync-fix/proof-checks.log

## Acceptance Coverage
- AC-001 -> T1.1, T1.2
- AC-002 -> T1.1, T1.2
- AC-003 -> T2.1, T2.2, T2.3

# Backup retention Tasks

## Phase Contract

Inputs: `spec.md`; module contexts for backup, config, API, UI and Helm.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: a task cannot be mapped to an AC or a surface.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/backup | T1.1, T1.2 |
| internal/config | T2.1 |
| internal/api | T2.2 |
| ui/src | T2.3 |
| deploy/helm | T3.1 |
| docs, README | T3.2 |
| version files | T3.3 |
| test, MinIO drill | T4.1 |
| spec/tasks | T4.2 |

## Implementation Context

- MVP Slice: opt-in retention with safe pair deletion and visible status; AC-001..AC-003.
- Key Rules: deletion only after successful upload; current cluster prefix only; keep `minSnapshots`; never fail the backup because pruning failed.
- Contracts: config keys/flags/env; `backup.Status.Retention`; `RunStatus.Pruned`/`RetentionError`.
- Proof Signals: unit tests for policy/selection, API/UI rendering, MinIO drill with `maxSnapshots=2`.
- Out of Scope: bucket lifecycle, escrow retention, cross-cluster cleanup.
- DEC-001: Keep retention opt-in with `maxSnapshots=0`, `maxAge=0`, `minSnapshots=2`.
- DEC-002: Use the object key's UTC timestamp for age; fall back to `LastModified` only when parsing fails.

## Phase 1: Backup core

Goal: implement safe, tested pruning inside the backup package.

- [x] T1.1 Add S3 object deletion and a pure retention selector that groups complete snapshot/manifest pairs and applies count/age/minimum rules. Touches: internal/backup/s3.go, internal/backup/s3_test.go, internal/backup/retention.go, internal/backup/retention_test.go
      Proof: test internal/backup/retention_test.go
- [x] T1.2 Run retention after a successful upload, expose policy/pruned/error in status, and cover success, disabled and failed-delete paths. Touches: internal/backup/service.go, internal/backup/service_test.go
      Proof: test internal/backup/service_test.go

## Phase 2: Config, API and UI

Goal: make the policy configurable and observable.

- [x] T2.1 Add retention config keys, flags, env bindings, redacted output and validation. Touches: internal/config/config.go, internal/config/config_test.go
      Proof: test internal/config/config_test.go
- [x] T2.2 Wire retention into the backend service and expose it through the existing backup status API. Touches: cmd/ans-backend/main.go, internal/api/backups_test.go, internal/api/module-context/context.md
      Proof: test internal/api/backups_test.go
- [x] T2.3 Show retention policy, pruned count and retention error on the Backups page. Touches: ui/src/api.ts, ui/src/pages/Backups.tsx, ui/src/pages/Backups.test.ts
      Proof: test ui/src/pages/Backups.test.ts

## Phase 3: Packaging and docs

Goal: ship the opt-in feature with clear production guidance.

- [x] T3.1 Add Helm retention values and backend env wiring. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml, test/helm/plugin-token-bootstrap.sh
      Proof: code deploy/helm/values.yaml
- [x] T3.2 Document defaults, recommended production values, S3 delete permission and UI behavior. Touches: README.md, docs/runbook.md, docs/ui.md, internal/module-context/context.md, deploy/helm/module-context/context.md, internal/config/module-context/changelog/, cmd/module-context/changelog/, internal/api/module-context/changelog/, ui/module-context/changelog/, deploy/helm/module-context/changelog/, deploy/plugin/module-context/changelog/, test/module-context/changelog/
      Proof: docs docs/runbook.md
- [x] T3.3 Bump chart/app/plugin/image versions to 0.6.1 and update release examples. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh, CONSTITUTION.md
      Proof: code deploy/helm/Chart.yaml

## Phase 4: Validation and close

Goal: prove the real S3 path and leave a reviewable package.

- [x] T4.1 Run Go/UI/chart checks and a MinIO drill with `maxSnapshots=2` plus restore of the newest pair. Touches: .specs/active/backup-retention/evidence.md
      Proof: manual .specs/active/backup-retention/evidence.md
- [x] T4.2 Align spec/tasks/changelogs with what shipped and run `speckeep check`. Touches: .specs/active/backup-retention/spec.md, .specs/active/backup-retention/tasks.md, internal/module-context/changelog/, internal/api/module-context/changelog/, internal/config/module-context/changelog/, cmd/module-context/changelog/, ui/module-context/changelog/, deploy/helm/module-context/changelog/, deploy/plugin/module-context/changelog/, test/module-context/changelog/, .speckeep/changelog/
      Proof: command exit=0 ./.speckeep/scripts/run-speckeep.sh check backup-retention

## Acceptance Coverage

- AC-001 -> T1.2, T2.1, T2.2, T3.1, T4.1
- AC-002 -> T1.1, T1.2, T4.1
- AC-003 -> T1.2, T2.2, T2.3, T3.2
- AC-004 -> T3.1, T4.1

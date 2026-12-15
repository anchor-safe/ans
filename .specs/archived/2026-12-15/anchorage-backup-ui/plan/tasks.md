# Anchorage Envelope Backup Visibility Tasks

## Phase Contract

Inputs: `spec.md` and module contexts for Anchorage, API, cmd, UI.
Outputs: admin API + proxy, Backups UI panel, compose/docs proof, 0.7.3 release references.
Stop if: a task cannot be proven or the scope grows beyond the listed surfaces.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/anchorage/backup.go, service.go, server.go | T1.1, T1.2, T4.1 |
| internal/api/anchorage.go, router.go | T2.1, T2.2, T4.1 |
| cmd/ans-backend/anchorage_admin.go, main.go | T2.2 |
| ui/src/api.ts, ui/src/pages/Backups.tsx | T3.1, T3.2 |
| ui/src/pages/Backups.test.ts, ui/src/api.test.ts | T4.1 |
| deploy/compose/anchorage-backup-smoke.sh | T4.2 |
| docs/anchorage.md, docs/ui.md, module contexts/changelogs | T4.2 |
| version/release files | T5.1, T5.2, T5.3 |

## Implementation Context

- MVP Goal: Backups page shows Anchorage envelope backup status and recent objects.
- Acceptance Boundaries: AC-001, AC-002, AC-003.
- Key Rules: keep keyset/credentials out of API/UI/logs; admin-only routes; preserve existing backup/escrow panels.
- Data/Domain Invariants: backup objects are opaque encrypted JSON; API exposes only key/size/last_modified and backup timestamps/errors.
- Contracts/Protocols: backend admin routes `GET /v1/anchorage/status`, `GET /v1/anchorage/backups`; Anchorage service adds `GET /v1/anchorage/backups`.
- Proof Signals: Go tests, `make ui-check`, helm lint, compose drill API assertions, version grep.
- Out of Scope: manual backup/escrow mutation endpoints for Anchorage; production cluster apply.

## Phase 1: Anchorage backup listing

- [x] T1.1 Add backup object/lister support to Anchorage S3 backup and service status/list API — `ans-backend anchorage` can return envelope object metadata and a disabled error when no sink exists. Touches: internal/anchorage/backup.go, internal/anchorage/service.go, internal/anchorage/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: code internal/anchorage/backup.go
- [x] T1.2 Add authenticated `GET /v1/anchorage/backups` and tests — endpoint returns `{objects:[]}` or 503 backup-disabled; auth still required. Touches: internal/anchorage/server.go, internal/anchorage/backup_test.go, internal/anchorage/server_test.go
      Proof: test internal/anchorage/server_test.go TestBackupAPIStatusAndList

## Phase 2: Backend admin proxy

- [x] T2.1 Add admin API contract and handlers `GET /v1/anchorage/status`, `GET /v1/anchorage/backups` — status returns enabled/state/backup with last_at/last_error; list returns objects or 503 unavailable; no secrets. Touches: internal/api/anchorage.go, internal/api/router.go, internal/api/anchorage_test.go, internal/api/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: code internal/api/anchorage.go
- [x] T2.2 Wire an HTTP Anchorage admin client in `ans-backend` and pass it to `api.New` — only when key-source is anchorage; client uses existing token/CA config and maps backup-disabled. Touches: cmd/ans-backend/anchorage_admin.go, cmd/ans-backend/anchorage_admin_test.go, cmd/ans-backend/main.go, cmd/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: code cmd/ans-backend/anchorage_admin.go

## Phase 3: Backups UI

- [x] T3.1 Add Anchorage status/list API types and methods in the UI client, and a Backups panel showing state, last upload/error and recent envelope objects with disabled/error/loading states. Touches: ui/src/api.ts, ui/src/pages/Backups.tsx, ui/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: code ui/src/api.ts
- [x] T3.2 Keep existing data backup/escrow panels working and refresh all panels via the page Refresh control. Touches: ui/src/pages/Backups.tsx
      Proof: code ui/src/pages/Backups.tsx

## Phase 4: Proof and documentation

- [x] T4.1 Add/update Go, UI and API tests covering status/list, admin-only access, disabled/unavailable states and panel rendering. Touches: internal/anchorage/backup_test.go, internal/anchorage/server_test.go, internal/api/anchorage_test.go, cmd/ans-backend/anchorage_admin_test.go, ui/src/pages/Backups.test.ts, ui/src/api.test.ts
      Proof: test ui/src/pages/Backups.test.ts
- [x] T4.2 Extend compose drill + docs/module contexts/changelogs for the API and UI visibility; verify in compose. Touches: deploy/compose/anchorage-backup-smoke.sh, docs/anchorage.md, docs/ui.md, internal/anchorage/module-context/context.md, internal/api/module-context/context.md, cmd/module-context/context.md, ui/module-context/context.md, internal/anchorage/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, internal/api/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, cmd/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, ui/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, test/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: manual .specs/active/anchorage-backup-ui/proof-compose.log

## Phase 5: 0.7.3 release prep

- [x] T5.1 Bump chart/appVersion/plugin version and image/test/doc defaults from 0.7.2 to 0.7.3. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/quickstart.md, docs/release.md, README.md, test/e2e-kind/raft.sh, test/e2e-kind/run.sh, test/helm/plugin-token-bootstrap.sh, deploy/helm/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, deploy/plugin/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, test/module-context/changelog/2026-12-15-190000-anchorage-backup-ui.md, .speckeep/changelog/2026-12-15-190000-anchorage-backup-ui.md
      Proof: chore deploy/helm/Chart.yaml
- [x] T5.2 Update production values/README in kube-additional-manifests for 0.7.3 and the visible Anchorage backup panel; do not apply the cluster. Touches: .specs/active/anchorage-backup-ui/proof-prod-prep.log (production repo outside worktree)
      Proof: manual .specs/active/anchorage-backup-ui/proof-prod-prep.log
- [x] T5.3 Run local verification (`make verify`, `make ui-check`, `make helm-lint`, plugin bootstrap test, compose drill) and record evidence. Touches: .specs/active/anchorage-backup-ui/proof-checks.log
      Proof: manual .specs/active/anchorage-backup-ui/proof-checks.log

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T2.1, T2.2, T3.1, T4.1, T4.2
- AC-002 -> T1.2, T2.1, T3.1, T4.1
- AC-003 -> T5.1, T5.2, T5.3

## Notes

- Production repo `/home/bzdv/WE_ON/INFRASTRUCTURE/kube-additional-manifests` is outside this git worktree; edits there are release prep only and must not be committed/applied by the agent.

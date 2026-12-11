# Anchorage envelope backup Tasks

## Phase Contract

Inputs: `spec.md`, Anchorage/Helm module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the backup would upload plaintext or the drill would depend on a real cluster.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/anchorage/backup.go, service.go, blob.go | T1.1, T1.2 |
| cmd/ans-backend/anchorage.go, cmd/ans-backend/anchorage_test.go, cmd/ans/anchorage.go | T1.2 |
| deploy/helm/values.yaml, templates/anchorage-statefulset.yaml | T2.1 |
| deploy/compose/docker-compose.anchorage-backup.yml, anchorage-backup-smoke.sh | T2.2 |
| test/helm/anchorage-render.sh, Makefile | T3.1 |
| docs, module contexts, changelog | T3.2 |
| gates, evidence | T3.3 |

## Implementation Context

- MVP Slice: envelope S3 copy + `restore-envelope` + Compose drill.
- Acceptance Boundaries: AC-001..AC-006.
- Key Rules: envelope is ciphertext; never upload the passphrase; failed upload does not fail local state; restore requires `--force` for an existing envelope.
- Data/Domain Invariants: `latest.json` is the restore target; timestamped objects preserve history; status carries `last_at`/`last_error`.
- Contracts/Protocols: S3 keys `<prefix>/latest.json` and `<prefix>/anchorage-<stamp>.json`; env `ANS_ANCHORAGE_BACKUP_S3_*`.
- Proof Signals: Go tests, render script, Compose drill log.
- Out of Scope: scheduled uploads, K8s Secret restore command, escrow replacement.
- DEC-001: upload on init/rotation/import and startup only.
- DEC-002: a backup failure is a warning, not a rollback.
- DEC-003: the Compose drill runs the backend on the host so it can be stopped and restored.

## Phase 1: Envelope backup

Goal: upload and restore the encrypted envelope.

- [x] T1.1 Add the S3 sink, upload on init/rotation/import/startup, status fields and failure isolation. Touches: internal/anchorage/backup.go, internal/anchorage/backup_test.go, internal/anchorage/service.go, internal/anchorage/blob.go
      Proof: code internal/anchorage/backup.go
- [x] T1.2 Add `--backup-s3-*`, `restore-envelope` and backup status in the CLI. Touches: cmd/ans-backend/anchorage.go, cmd/ans-backend/anchorage_test.go, cmd/ans/anchorage.go
      Proof: code cmd/ans-backend/anchorage.go runAnchorageRestoreEnvelope

## Phase 2: Wiring

Goal: make it configurable from Helm and provable in Compose.

- [x] T2.1 Add `anchorage.backup` values and environment/Secret wiring. Touches: deploy/helm/values.yaml, deploy/helm/templates/anchorage-statefulset.yaml
      Proof: code deploy/helm/templates/anchorage-statefulset.yaml
- [x] T2.2 Add the Compose stack and the backup/restore drill. Touches: deploy/compose/docker-compose.anchorage-backup.yml, deploy/compose/anchorage-backup-smoke.sh
      Proof: code deploy/compose/anchorage-backup-smoke.sh

## Phase 3: Tests, docs and close

Goal: prove and document the path.

- [x] T3.1 Extend the render script for the backup env and add the Make target. Touches: test/helm/anchorage-render.sh, Makefile
      Proof: code test/helm/anchorage-render.sh
- [x] T3.2 Document envelope backup/restore and update contexts/changelogs. Touches: docs/anchorage.md, docs/runbook.md, deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/, internal/anchorage/module-context/context.md, internal/anchorage/module-context/changelog/, cmd/module-context/context.md, cmd/module-context/changelog/, test/module-context/context.md, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/anchorage.md
- [x] T3.3 Run Go tests, `make helm-lint`, `make verify`, `make ui-check` and the Compose drill; record evidence. Touches: .specs/active/anchorage-backup/drill.log, .specs/active/anchorage-backup/evidence.md, .specs/active/anchorage-backup/spec.md, .specs/active/anchorage-backup/tasks.md
      Proof: manual .specs/active/anchorage-backup/drill.log

## Acceptance Coverage

- AC-001 -> T1.1
- AC-002 -> T1.1
- AC-003 -> T1.2
- AC-004 -> T2.1, T3.1
- AC-005 -> T2.2, T3.3
- AC-006 -> T3.2

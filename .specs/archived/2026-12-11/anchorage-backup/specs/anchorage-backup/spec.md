# Anchorage envelope backup and Compose drill

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/anchorage/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: upload the encrypted Anchorage envelope to an S3-compatible bucket, restore it into a file store, wire it through Helm, and prove envelope + data backup/restore in Compose.
- Out of scope: scheduled envelope backups (the envelope changes only on init/rotation/import), restoring directly into a Kubernetes Secret from the CLI, extra encryption beyond the existing envelope, multiple buckets.

## Goal

A lost Kubernetes Secret or Compose volume no longer means an unrecoverable keyset: the encrypted envelope is in S3, the operator can restore it, cast off with the passphrase and then restore the data snapshot. The full path is proven in Compose.

## Requirements

- RQ-001 On init, rotation/import and startup, upload the encrypted envelope to `<prefix>/latest.json` and a timestamped copy; never upload the passphrase or plaintext keyset.
- RQ-002 A failed upload must not roll back a successful local save; expose the last result in `/v1/anchorage/status` and the CLI.
- RQ-003 Add `--backup-s3-*` flags with environment defaults and S3 credentials from environment variables.
- RQ-004 Add `ans-backend anchorage restore-envelope --from <file> --data-dir <dir> [--force]`; validate the envelope and write it 0600.
- RQ-005 Add Helm `anchorage.backup` values and environment wiring; require an existing S3 credentials Secret and fail without endpoint/bucket.
- RQ-006 Add a Compose stack (MinIO + Anchorage) and a drill that backs up, wipes the Anchorage volume, restores the envelope from S3, exports the keyset, restores the data snapshot and reads the value.
- RQ-007 Document the Kubernetes Secret restore path and the full DR order with `restore.enabled`.
- RQ-008 Add a Make target and render assertions.

## Non-Goals

- A CronJob or periodic upload; the envelope only changes on explicit operations.
- Automatic cast off after restore.
- Copying the age identity or passphrase to S3.
- Replacing key escrow; the envelope copy is an extra artifact, not the keyset escrow.

## Acceptance Criteria

### AC-001 Envelope upload

- **Given** a configured S3 bucket, **When** Anchorage initializes or rotates, **Then** `latest.json` and a timestamped copy contain the encrypted envelope, and status shows the last upload.
- Evidence: `internal/anchorage/backup_test.go`.

### AC-002 Upload failure is non-blocking

- **Given** an S3 failure, **When** init or rotation runs, **Then** the local state still succeeds and status carries the error.
- Evidence: `internal/anchorage/backup_test.go`.

### AC-003 Restore envelope

- **Given** a downloaded envelope, **When** `restore-envelope` runs on an empty data directory, **Then** the file is written 0600 and validates; an existing envelope requires `--force`.
- Evidence: `cmd/ans-backend/anchorage_test.go`.

### AC-004 Helm wiring

- **Given** `anchorage.backup.enabled=true`, **When** the chart renders, **Then** the container gets the S3 endpoint/bucket/prefix/credentials environment; without an existing Secret or endpoint/bucket it fails.
- Evidence: `test/helm/anchorage-render.sh`.

### AC-005 Compose drill

- **Given** the Compose stack, **When** `deploy/compose/anchorage-backup-smoke.sh` runs, **Then** the data backup succeeds, the Anchorage volume is wiped, the envelope is restored from S3, and the data snapshot restores with the recovered keyset.
- Evidence: `drill.log`.

### AC-006 Documentation

- **Given** the runbook, **When** an operator loses the Anchorage Secret, **Then** the envelope/lifeboat/escrow restore order and the `fetch-key` interaction are documented.
- Evidence: `docs/anchorage.md`, `docs/runbook.md`.

## Assumptions

- The S3 bucket and credentials are separate from the passphrase and age identity.
- The envelope is already ciphertext; S3 SSE is optional.
- Compose uses test-only credentials and a passphrase file.

## Open Questions

none — upload on change/startup and a Compose drill were chosen.

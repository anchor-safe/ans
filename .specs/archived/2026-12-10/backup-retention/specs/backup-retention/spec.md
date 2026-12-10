# Backup retention

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/module-context/context.md, internal/api/module-context/context.md, ui/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: opt-in retention for schema-4 S3 backups, visible in API/UI and configurable through flags/env/Helm.
- Out of scope: S3 bucket lifecycle automation, cross-cluster cleanup, key-escrow retention, restore policy.

## Goal

Operators can cap backup storage without hand-deleting objects. Retention stays disabled by default, and when enabled it removes only complete snapshot/manifest pairs for the current cluster while preserving a safety floor.

## Requirements

- RQ-001 Retention is opt-in: with `maxSnapshots=0` and `maxAge=0` the backend never deletes objects.
- RQ-002 Settings are `backup.retention.max_snapshots`, `max_age` and `min_snapshots`, with matching `ANS_BACKUP_RETENTION_*` env names and `--backup-retention-*` flags.
- RQ-003 After a successful backup, retention prunes only objects under `backup.s3.prefix/<current-cluster-id>/`.
- RQ-004 A snapshot is deleted only together with its manifest; orphan objects and other prefixes/cluster IDs are left untouched.
- RQ-005 The newest `minSnapshots` are always kept. A snapshot is eligible when it exceeds `maxSnapshots` or is older than `maxAge`; both limits may apply.
- RQ-006 Pruning failure does not fail the backup; status reports the error and the number of pruned pairs.
- RQ-007 The backup status and Backups page show the active retention policy and last prune result.
- RQ-008 Production docs recommend `30 snapshots / 90 days / min 2`; the chart default remains disabled.

## Non-Goals

- Bucket lifecycle policies, versioning, object-lock or compliance retention.
- Deleting key-escrow objects or backups from another cluster/store ID.
- Per-prefix policies or retention for exported local archives.

## Acceptance Criteria

### AC-001 Opt-in configuration

- Why: automatic deletion must never surprise an operator.
- **Given** default values, **When** a backup runs, **Then** no object is deleted and status shows retention disabled.
- **Given** `max_snapshots` or `max_age`, **When** config loads, **Then** validation accepts non-negative values, requires `min_snapshots >= 1`, and rejects `min_snapshots > max_snapshots` when both are set.
- Evidence: config tests and backup service tests.

### AC-002 Safe pruning

- Why: retention must not remove the only recoverable backup or another cluster's data.
- **Given** several complete pairs in the current cluster prefix, **When** retention runs, **Then** the newest `min_snapshots` stay, count/age limits are applied to older pairs, and only snapshot+manifest pairs are removed.
- **Given** objects under another prefix or cluster ID, **When** retention runs, **Then** they are unchanged.
- Evidence: `internal/backup` retention tests.

### AC-003 Observable status

- Why: operators need to know what policy ran and what it removed.
- **Given** a successful run with pruning, **When** status is read, **Then** the response includes the retention policy, `pruned` count and any `retention_error`.
- **Given** pruning fails, **Then** the backup still reports `ok=true` with a visible retention error.
- Evidence: API/UI tests.

### AC-004 Schedule and MinIO validation

- Why: the feature must work with the real S3 path.
- **Given** `maxSnapshots=2`, **When** three backups complete, **Then** MinIO contains only the two newest snapshot+manifest pairs for the current cluster, and the newest pair restores.
- Evidence: `test/restore` or a captured MinIO drill log.

## Assumptions

- One cluster ID per release; other clusters' objects must survive.
- `minSnapshots` is a hard floor, not a target.
- S3 credentials may delete objects under the backup prefix; production IAM must allow `DeleteObject`.
- An object key's embedded UTC timestamp is the retention age source.

## Open Questions

none — opt-in behavior and defaults were confirmed.

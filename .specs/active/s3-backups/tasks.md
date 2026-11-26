# S3 Backups Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `contracts/backup.md`.
Outputs: ordered backend, UI, ops and validation tasks with acceptance coverage.
Stop if: a task would change the backup format or security scope without a spec update.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/backup/document.go, manifest.go, archive.go, *_test.go | T1.1, T1.4 |
| internal/store/raft/snapshot.go, snapshot_test.go, identity_test.go, fsm.go | T1.2 |
| internal/store/bbolt/export.go, export_test.go | T1.3 |
| internal/config/config.go, config_test.go | T2.1 |
| internal/backup/s3.go, s3_test.go, go.mod, go.sum | T2.2 |
| internal/backup/service.go, service_test.go | T2.3 |
| internal/api/backups.go, backups_test.go, router.go, internal/backup/service.go | T3.1 |
| cmd/ans-backend/main.go | T3.1, T4.1, T4.2 |
| ui/src/api.ts, api.test.ts, pages/Backups.tsx, App.tsx, Layout.tsx | T3.2 |
| internal/backup/scheduler.go, scheduler_test.go, service.go | T4.1 |
| internal/backup/verify.go, verify_test.go, internal/restore/restore.go, restore_test.go, internal/store/raft/restore.go, restore_test.go | T4.2 |
| deploy/helm/values.yaml, backend-statefulset.yaml, deploy/compose/docker-compose.yml | T5.1 |
| docs/runbook.md, docs/auth.md, docs/raft.md, docs/ui.md | T5.2 |
| test/restore/ | T5.4 |

## Implementation Context

- MVP Goal: a configured S3-compatible destination receives a verified logical snapshot on demand and on schedule, and an admin sees it in Backups.
- Acceptance Boundaries: AC-001 through AC-007; format + S3 + manual run first, restore/ops next.
- Key Rules: the key never enters S3; snapshots contain ciphertext and identities only; leader-only scheduling; single-flight; credentials from env/Secret only; no application-side deletes; insecure TLS is an explicit off-by-default opt-in and a custom CA is preferred.
- Data/Domain Invariants: store schema 3 unchanged; document schema 3; manifest format 1 with SHA-256 and `key_sha256`; restore is atomic and offline.
- Contracts/Protocols: `contracts/backup.md`; additive `/v1/backups/status`, `/v1/backups`, `/v1/backups/run`; additive `backup.*` config.
- Proof Signals: unit/race tests, MinIO smoke, restore drill, `helm lint`, `make ui-check`, browser pass.
- Out of Scope: key escrow/key in S3, live restore, 3-node topology rebuild, PITR, UI credential/schedule editing, app-side retention deletes.
- DEC-001 shared document; DEC-002 MinIO SDK; DEC-003 leader-only service + forward; DEC-004 config-only creds/schedule; DEC-005 offline restore to a fresh data dir; DEC-006 temp file + manifest; DEC-007 key fingerprint; DEC-008 lifecycle retention.
- Defaults: daily `02:00 UTC`, 30-day lifecycle, SSE `AES256`, gzip, backup disabled until configured.
- Local smoke: compose profile `backup` runs `pgsty/minio` + `pgsty/mc`, creates the `ans-backups` bucket, and points the backend at path-style HTTP with test-only credentials.

## Phase 1: Backup Format

Goal: freeze the logical document and prove both stores can export it without plaintext.

- [x] T1.1 Define the shared backup document and manifest — schema/format constants, JSON types, validation and redaction-safe fields are covered by unit tests. Touches: internal/backup/document.go, internal/backup/document_test.go
      Proof: code internal/backup/document.go
- [x] T1.2 Make the Raft snapshot use the shared document — the existing snapshot schema stays compatible and an export method is available to the backup service. Touches: internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go, internal/store/raft/identity_test.go, internal/store/raft/fsm.go
      Proof: test internal/store/raft/snapshot_test.go
- [x] T1.3 Add bbolt export/import — one read transaction exports meta, projects, secrets and identities; import writes a fresh database atomically and round-trips. Touches: internal/store/bbolt/export.go, internal/store/bbolt/export_test.go
      Proof: test internal/store/bbolt/export_test.go
- [x] T1.4 Add manifest/checksum/key-fingerprint handling — gzip temp artifacts, SHA-256, keyset fingerprint and orphan-manifest rules are validated. Touches: internal/backup/manifest.go, internal/backup/archive.go, internal/backup/archive_test.go
      Proof: test internal/backup/archive_test.go

## Phase 2: S3, Config and Service

Goal: upload a verified snapshot manually before adding scheduling or UI.

- [x] T2.1 Add backup configuration — endpoint, bucket, region, prefix, path-style, TLS/CA, explicit off-by-default insecure TLS, SSE/KMS, schedule, timeout, enabled; credentials come from env/Secret and redaction covers them. Touches: internal/config/config.go, internal/config/config_test.go
      Proof: code internal/config/config.go
- [x] T2.2 Implement the S3-compatible client — upload multipart, list/get objects, SSE, path-style, custom CA and explicit insecure TLS behind an interface, proven with fake HTTP/TLS S3 servers. Touches: internal/backup/s3.go, internal/backup/s3_test.go, go.mod, go.sum
      Proof: test internal/backup/s3_test.go
- [x] T2.3 Implement the backup service — snapshot source, temp/gzip/checksum, snapshot+manifest upload, single-flight, status and error mapping; tests cover empty store and upload failure. Touches: internal/backup/service.go, internal/backup/service_test.go
      Proof: test internal/backup/service_test.go

## Phase 3: API and UI

Goal: an admin can see the destination and run a backup; nobody else can.

- [x] T3.1 Add admin backup endpoints — status, history and run-now under the forward group, wired to the service in `main`, with audit and role tests. Touches: internal/api/backups.go, internal/api/backups_test.go, internal/api/router.go, internal/backup/service.go, cmd/ans-backend/main.go
      Proof: test internal/api/backups_test.go
- [x] T3.2 Build the Backups page — admin-only route/nav, status cards, destination without secrets, history table, Run now, and disabled/loading/error states; API client tests cover the endpoints. Touches: ui/src/api.ts, ui/src/api.test.ts, ui/src/pages/Backups.tsx, ui/src/App.tsx, ui/src/components/Layout.tsx
      Proof: code ui/src/pages/Backups.tsx

## Phase 4: Scheduler and Restore

Goal: make backups automatic and provably restorable.

- [x] T4.1 Add the leader-only scheduler — cron/UTC, single-flight, timeout, retry, leadership-loss abort and next-run status; tests simulate leader changes. Touches: internal/backup/scheduler.go, internal/backup/scheduler_test.go, internal/backup/service.go, cmd/ans-backend/main.go
      Proof: test internal/backup/scheduler_test.go
- [x] T4.2 Add the offline restore command — verify manifest, checksum, schema and key fingerprint, import into bbolt or fresh Raft FSM, atomic write, accept the same CA/insecure TLS options, and refuse corrupt/mismatched input. Touches: internal/backup/verify.go, internal/backup/verify_test.go, internal/restore/restore.go, internal/restore/restore_test.go, internal/store/raft/restore.go, internal/store/raft/restore_test.go, cmd/ans-backend/main.go
      Proof: test internal/restore/restore_test.go

## Phase 5: Operations and Validation

Goal: ship the configuration and prove the path end to end.

- [x] T5.1 Add Helm and compose support — opt-in backup values, credentials Secret/env refs, TLS/CA plus explicit off-by-default insecure TLS, and a `backup` profile with `pgsty/minio` + `pgsty/mc` that creates `ans-backups`; no credentials in ConfigMaps. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml, deploy/compose/docker-compose.yml
      Proof: code deploy/helm/values.yaml
- [x] T5.2 Document the operations — S3 keys/permissions, TLS, lifecycle retention, key separation, schedule/restore and the Backups checklist. Touches: docs/runbook.md, docs/auth.md, docs/raft.md, docs/ui.md
      Proof: docs docs/runbook.md
- [x] T5.3 Run the automated gates — race tests, `make ui-check`, `helm lint`, `docker compose --profile backup` smoke against `pgsty/minio` with `pgsty/mc`, and the Backups browser pass. Touches: internal/backup/service_test.go, ui/src/pages/Backups.tsx
      Proof: docs docs/ui/backups.png
- [x] T5.4 Record the restore drill — backup → wipe → restore → start → read, with negative checksum/schema/key cases and operator evidence. Touches: test/restore/restore_test.go, test/restore/s3_test.go
      Proof: test test/restore/s3_test.go

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.3, T5.3
- AC-002 -> T1.4, T2.2, T2.3, T5.3
- AC-003 -> T2.3, T3.1, T4.1, T5.3
- AC-004 -> T3.1, T3.2, T5.3
- AC-005 -> T1.3, T4.2, T5.4
- AC-006 -> T2.1, T2.2, T4.2, T5.2
- AC-007 -> T2.1, T5.1, T5.2, T5.3
- AC-008 -> T2.1, T2.2, T4.2, T5.1, T5.2

## Notes

- Keep `backup.enabled` false by default; every new surface is inert until configured.
- Freeze the document/manifest before S3/UI work; changing it later means a format version bump.
- Do not add `DeleteObject` to the backend role; lifecycle owns retention.
- Restore stays CLI-only and offline; do not expose it under `/v1`.

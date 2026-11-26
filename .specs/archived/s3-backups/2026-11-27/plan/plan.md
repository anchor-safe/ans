# S3 Backups Plan

## Phase Contract

Inputs: `spec.md`, `contracts/backup.md`, existing store/config/API/UI surfaces.
Outputs: implementation plan; no `data-model.md` (no store schema change).
Stop if: restore scope or security invariants would require a spec change.

## Goal

Add a shared logical-snapshot format, an S3-compatible uploader, a leader-only scheduler, an admin status/run-now surface and an offline restore command. Keep the current API, store schema and key separation intact: backups contain ciphertext and identities, never the key.

## MVP Slice

- Logical document + bbolt/Raft exporters + manifest/checksum.
- S3 upload + config + manual `Run now` + admin status.
- AC-001, AC-002, AC-004.

## First Validation Path

1. Run `go test -race ./internal/backup/ ./internal/store/bbolt/ ./internal/store/raft/`.
2. Start compose with the MinIO profile, configure a test bucket and press **Run now**.
3. Inspect the object/manifest in MinIO, then run the restore drill against a fresh data directory and read one value.
4. Open `/backups` as admin and confirm status, history and audit; confirm a non-admin gets `403`.

## Scope

- New `internal/backup` package: document, manifest, S3 client, service, scheduler and restore primitives.
- bbolt and Raft export and import adapters; config, API, UI, Helm, compose and docs.
- No store schema change, no key upload, no live restore and no UI credential/schedule editing.

## Performance Budget

- Backup runs in the background; API p99 and readiness are unchanged while it runs.
- Snapshot memory stays proportional to the logical document; the current FSM export is map-based, so v1 uses a temp file and tests a representative dataset; a streaming exporter is a follow-up if a 1 GiB drill exceeds the memory budget.
- S3 upload is multipart and bounded by the configured timeout; no unbounded in-memory buffering.

## Implementation Surfaces

| Surface | Kind | Why |
|---|---|---|
| `internal/backup/document.go` | new | Shared logical document and validation. |
| `internal/backup/manifest.go` | new | Manifest, checksum and key fingerprint. |
| `internal/backup/archive.go` | new | Temp archive and compression handling. |
| `internal/backup/s3.go` | new | S3-compatible client for upload, list and get. |
| `internal/backup/service.go` | new | Snapshot, upload, status and single-flight. |
| `internal/backup/scheduler.go` | new | Leader gate, cron and next-run state. |
| `internal/backup/restore.go` | new | Verify and import into a fresh data dir. |
| `internal/store/bbolt/export.go` | new | Consistent export and import in one read transaction. |
| `internal/store/raft/snapshot.go` | modified | Reuse the shared document; expose export for backup. |
| `internal/config/config.go` | modified | `backup.*` settings, environment or Secret credentials and redaction. |
| `internal/api/backups.go` | new | Admin status, history and run-now handlers. |
| `internal/api/router.go` | modified | Register the backup routes and service option. |
| `cmd/ans-backend/main.go` | modified | Wire the service, scheduler and `restore` subcommand. |
| `ui/src/pages/Backups.tsx` | new | Admin-only status, history and run-now page. |
| `ui/src/App.tsx` | modified | Add the admin-only `/backups` route. |
| `ui/src/components/Layout.tsx` | modified | Add the admin Backups nav item. |
| `ui/src/api.ts` | modified | Backup status, history and run client types. |
| `deploy/helm/values.yaml` | modified | Opt-in backup values. |
| `deploy/helm/templates/backend-statefulset.yaml` | modified | Credentials env and backup flags. |
| `deploy/compose/docker-compose.yml` | modified | `backup` profile with `pgsty/minio` and `pgsty/mc` for local smoke. |
| `docs/runbook.md` | modified | S3 config, key separation and restore. |
| `docs/auth.md` | modified | Admin-only backup surface. |
| `docs/ui.md` | modified | Backups page checklist. |
| `go.mod` | modified | S3-compatible client and cron parser. |

## Bootstrapping Surfaces

- `contracts/backup.md` is the format authority; the shared document type and manifest land before any S3 work.
- `internal/backup` must exist before storage adapters can expose export and import.
- No database migration or bootstrapping of existing stores.

## Architecture Impact

- Local: a new background service next to the store; storage packages gain export and import methods; API gains admin endpoints; UI gains one admin route.
- Cross-boundary: S3-compatible storage, Helm Secret/env, MinIO dev service, offline restore CLI.
- Compatibility: additive config/API/UI; backup format versioned; schema 3 unchanged; default disabled.

## Acceptance Approach

- AC-001 -> shared document + bbolt/Raft export tests; known-value scan proves no plaintext in the object.
- AC-002 -> fake S3 contract test + MinIO smoke; object key, manifest, checksum and SSE inspected.
- AC-003 -> scheduler tests with a leader resolver, concurrent run, leadership loss and follower forwarding.
- AC-004 -> API role matrix + Vitest/browser; Backups page status, history and run-now; audit assertion.
- AC-005 -> restore drill: backup, wipe, restore, start, read; negative checksum/schema/key cases.
- AC-006 -> redaction test, response/log scan, object scan and bucket-permission review.
- AC-007 -> docs/Helm review, `helm lint`, compose MinIO smoke; lifecycle and key-separation notes.
- AC-008 -> config/S3/restore TLS options; self-signed test proves default failure and explicit opt-in; redaction review.

## Data and Contracts

- Data model: **no change**; schema 3 encrypted records, identities and meta stay as they are.
- New external contract: `contracts/backup.md` (document, manifest, object layout, S3 permissions, restore rules).
- Additive API: `GET /v1/backups/status`, `GET /v1/backups`, `POST /v1/backups/run`; admin-only.
- Additive config; credentials from environment or Secret; no plaintext key or token in responses.

## Implementation Strategy

- DEC-001 Shared logical document instead of file/PVC copies
  Why: one format for bbolt and Raft, portable, verifiable; the Raft snapshot already has the schema-3 shape.
  Tradeoff: refactors the Raft snapshot type into a shared package and adds a bbolt exporter.
  Affects: `internal/backup`, `internal/store/raft/snapshot.go`, `internal/store/bbolt`.
  Validation: same document from both stores; existing snapshot tests remain green.

- DEC-002 MinIO Go SDK for S3-compatible storage
  Why: first-class path-style/endpoint support and static credentials match the chosen S3-compatible target; smaller surface than AWS SDK v2.
  Tradeoff: no IRSA/AWS-native auth; AWS still works with endpoint and static credentials; the client is behind an interface.
  Affects: `go.mod`, `internal/backup/s3.go`.
  Validation: fake S3 contract plus MinIO smoke; no vendor types leak into the service.

- DEC-003 Leader-only `backup.Service` with existing forward middleware
  Why: one writer avoids duplicate objects; the API already forwards writes to the leader.
  Tradeoff: followers cannot run background work; `Run now` depends on a known leader.
  Affects: `internal/backup`, `internal/api/backups.go`, `router.go`, `cmd/ans-backend`.
  Validation: leader switch, follower forward and concurrent-run tests.

- DEC-004 Config-only credentials and schedule; UI is status + Run now
  Why: keeps S3 secrets out of the store and UI and avoids a replicated settings schema.
  Tradeoff: schedule changes require a restart; UI cannot edit the destination.
  Affects: `internal/config`, Helm values/Secret, `Backups.tsx`.
  Validation: redaction test; UI response/network inspection proves no credentials.

- DEC-005 Offline restore subcommand, fresh data dir only
  Why: avoids live-cluster corruption and keeps the key operator-managed; one binary ships the restore path.
  Tradeoff: no live restore; three-node membership rebuild stays the existing PVC/re-bootstrap procedure.
  Affects: `cmd/ans-backend` restore mode, `internal/backup/restore.go`, runbook.
  Validation: bbolt and Raft-FSM restore drills; refusal on corrupt object, schema or key.

- DEC-006 Temp file + manifest sidecar + gzip/SSE
  Why: bounded upload memory and a small verification object; multipart handles large snapshots.
  Tradeoff: two objects per run; an orphan snapshot without a manifest is ignored.
  Affects: `internal/backup/service.go`, `contracts/backup.md`.
  Validation: checksum/corrupt/missing-manifest tests; MinIO object inspection.

- DEC-007 Key fingerprint, never key material
  Why: restore can detect the wrong keyset before writing; the S3 object remains useless without the key.
  Tradeoff: the manifest reveals a key fingerprint; bucket access stays sensitive.
  Affects: manifest, restore, docs.
  Validation: wrong-key restore refusal; object scan has no key material.

- DEC-008 Lifecycle retention; no application deletes
  Why: least privilege and no accidental data loss; the user chose status/run-now, not retention editing.
  Tradeoff: operators must configure bucket lifecycle; the app cannot prune.
  Affects: docs, Helm, S3 policy.
  Validation: docs/policy review; S3 role has no `DeleteObject`.

- DEC-009 Explicit off-by-default insecure TLS
  Why: internal S3 endpoints sometimes present certificate chains that fail library validation; a custom CA is preferred, but an escape hatch is required.
  Tradeoff: disables MITM protection; it is opt-in, redacted, documented and never the default.
  Affects: config, S3 client, restore CLI, Helm, docs.
  Validation: self-signed TLS test proves default failure and opt-in success; redaction test.

## Incremental Delivery

### MVP (First Value)

- Shared document/manifest/export + S3 upload + manual run/status API + minimal Backups page.
- Covers AC-001, AC-002, AC-004. Validate with unit tests + MinIO + browser.

### Iterative Expansion

- Scheduler/leader gate: AC-003; validate with leader-switch tests.
- Restore command and drill: AC-005; validate before calling the feature complete.
- Helm/compose/docs/permissions: AC-006, AC-007; validate with `helm lint` and the documented drill.

## Sequencing Notes

1. Contract + document + exporters; freeze the format before S3/UI.
2. Config + S3 client + service manual run.
3. API + Backups page.
4. Scheduler/leader forwarding; then restore.
5. Helm, MinIO compose, docs and security review.
- `backup.enabled` defaults false; the feature is inert until configured.
- Restore can be implemented in parallel with UI after the document is stable.

## Risks

- Raft topology restore is not solved by a logical data snapshot.
  Mitigation: v1 scope is a fresh data dir; document the PVC/re-bootstrap path; keep membership automation out.
- Snapshot export is map-based and can be memory-heavy.
  Mitigation: temp file, timeout, multipart, representative 1 GiB drill; streaming exporter if needed.
- S3-compatible providers differ on SSE/multipart/list semantics.
  Mitigation: MinIO required smoke, fake contract, path-style, configurable SSE; no vendor-specific calls.
- Credentials can leak through logs/config/UI.
  Mitigation: environment or Secret only, redacted config, no credential fields in API/UI, tests.
- Leader change or concurrent manual run.
  Mitigation: single-flight, leader check, abort on loss, forward run-now.
- Key loss makes backups unusable.
  Mitigation: key fingerprint in manifest, key-separation docs, restore drill with a key from the separate system.
- Identity token hashes in the object make the bucket sensitive.
  Mitigation: SSE, least-privilege bucket, no token values, docs.
- Insecure TLS removes MITM protection.
  Mitigation: off by default, explicit opt-in, redacted config, docs warning; custom CA is the primary path.

## Rollout and Compatibility

- Config and API are additive; no schema migration.
- Disabled by default; no readiness or API change when unset.
- Helm ships opt-in values and a credentials Secret; compose gets an optional MinIO profile.
- No app-side deletes; lifecycle is an operator action.
- Monitor status/logs/audit; backup failures do not fail readiness.
- Restore is offline; a three-node cluster restore remains the documented PVC/re-bootstrap path.

## Validation

- Unit: document, export and import, manifest/checksum, key fingerprint, S3 fake and self-signed TLS, config redaction, scheduler/single-flight, restore negatives.
- API: admin/non-admin matrix, run-now forwarding, status and history, audit.
- UI: Backups page at 375/768/1440, disabled/error/loading, no credentials.
- Integration: MinIO compose, object/manifest inspection, restore drill, `helm lint`, `go test -race`, `make ui-check`.
- Proves AC-001 through AC-007 and DEC-001 through DEC-008.

## Constitution Compliance

- No conflicts: no key in S3, no plaintext in objects/logs, backend remains the authorization boundary, audit covers manual runs, no schema change, restore stays an offline operator action.

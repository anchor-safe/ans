# S3 Backups

## Scope Snapshot

- In scope: consistent logical snapshots of the encrypted store, scheduled leader-only upload to S3-compatible storage, an admin status/run-now surface, and an offline restore command.
- Out of scope: key escrow or key material in S3, live-cluster restore, incremental/point-in-time backups, UI editing of credentials or schedule, and automated Raft topology rebuild.

## Goal

An administrator can point Anchor Safe at S3-compatible storage once and trust that the encrypted store is captured on a schedule without pausing the API, while the key stays in a separate system. Success is visible when the Backups page shows a verified object and checksum, MinIO receives the same object through a standard S3 API, and an offline restore from that object plus the key returns byte-identical values.

## Primary User Flow

1. Starting point: the operator configures the S3 endpoint, bucket, prefix, credentials, schedule and TLS settings through config/Helm.
2. Main interaction: the Raft leader runs the schedule, exports a consistent logical snapshot, writes a manifest and uploads both; the admin can press **Run now**.
3. Outcome: the Backups page shows last success, next run and history; the object verifies against its SHA-256; `/readyz` and API traffic are unaffected.
4. Failure/fallback: a failed run is reported without stopping the service; the next scheduled run retries; concurrent runs are refused; a restore refuses a corrupt object, wrong schema or missing key.

## MVP Slice

- Snapshot + manifest + S3 upload + admin status/run-now: AC-001 through AC-004.
- Offline restore, security evidence and operations docs: AC-005 through AC-007.

## Scope

- Backend: a shared logical snapshot document, bbolt/Raft exporters, manifest/checksum, S3 uploader, scheduler, backup service and admin API.
- UI: an admin-only Backups page with status, history and **Run now**; no credentials or schedule editing.
- Operations: config/Helm values, S3-compatible endpoint support, MinIO for local development, restore CLI and runbook.
- Documentation and tests for the format, security model and restore drill.

## Context

- The store is schema 3: encrypted project indexes and per-secret records. Values are rendered only by the backend.
- Raft already exposes a consistent `FSM.Snapshot()` JSON document; bbolt needs an equivalent export inside a read transaction. Copying `store.db` while the backend runs is unsafe.
- The runbook requires data and key backups in separate systems. The key must never be uploaded to the backup bucket.
- Access is additive and the backend is the authorization boundary; admin-only surfaces follow the existing `/v1` and UI patterns.
- There is no S3 client or backup scheduler today; config is resolved at startup and redacted for logs.
- A logical snapshot preserves data and identities, not Raft membership. Cluster topology recovery remains the existing PVC/re-bootstrap procedure.

## Requirements

- RQ-001 A backup MUST be a versioned logical snapshot of encrypted project/secret records, identities and store/cluster metadata; it MUST NOT contain plaintext values or the encryption key.
- RQ-002 bbolt and Raft MUST export the same document shape from a consistent read, without stopping writes or copying a live database file.
- RQ-003 Every backup MUST write a manifest with schema, app version, timestamp, size, SHA-256, cluster/store id and applicable revision/index; restore MUST verify it.
- RQ-004 The backend MUST upload the snapshot and manifest to an S3-compatible endpoint, bucket and prefix, with SSE and an object path that cannot collide across clusters.
- RQ-005 Only the Raft leader MUST run scheduled backups; a follower MUST forward **Run now**; leadership loss MUST abort the run and leave a retryable error.
- RQ-006 The scheduler MUST be single-flight, bounded by a timeout, and MUST expose the last result and next run without failing readiness.
- RQ-007 S3 credentials MUST come from environment/Secret configuration only; they MUST NOT appear in the UI, API responses, logs or ConfigMaps.
- RQ-008 The Backups page and API MUST be admin-only, show destination metadata without secrets, list recent backups, and audit every manual run.
- RQ-009 An offline restore command MUST read S3 or a local file, verify checksum/schema, require the matching key, and refuse a corrupt object or mismatched key without writing partial state.
- RQ-010 Retention MUST be delegated to bucket lifecycle in this version; the backend MUST NOT delete objects unless a future explicit policy is added.
- RQ-011 A failed backup MUST NOT block API reads/writes and MUST NOT report readiness failure; the error and retry are visible in status.
- RQ-012 The configuration MUST support a custom CA and an explicit `insecure_skip_verify` opt-in for internal certificates that fail validation; insecure TLS MUST be off by default, visible in redacted configuration, and documented as removing MITM protection.

## Out of Scope

- Uploading the encryption key, key escrow, or a one-click restore that fetches the key.
- Restoring into a live Raft node or rebuilding cluster membership automatically.
- Incremental, WAL-based or point-in-time recovery; one logical object per run.
- Editing S3 credentials, endpoint or schedule from the UI; schedule is config-only.
- Application-side object deletion, Object Lock automation, or cross-region replication.
- New store schema or changes to existing encrypted records.

## Acceptance Criteria

### AC-001 Consistent logical snapshot

- **Given** a store with projects, secrets and identities
- **When** a backup runs on the leader
- **Then** bbolt and Raft produce the same versioned document shape, the snapshot contains ciphertext only, and no plaintext value or key material is present.
- Evidence: exporter tests for both stores; a known-value scan of the object and logs.

### AC-002 S3-compatible upload

- **Given** a configured S3-compatible endpoint, bucket and prefix
- **When** the backup uploads
- **Then** the object and manifest land under the expected key, SSE is applied, the checksum matches, and a listing shows the backup.
- Evidence: fake S3 contract test plus a MinIO smoke test; object metadata inspection.

### AC-003 Leader-only scheduling

- **Given** a three-node Raft cluster and a schedule
- **When** the timer fires or an admin presses **Run now**
- **Then** only the leader writes; a follower forwards the request; a second run is refused while one is active; leadership loss aborts the run.
- Evidence: scheduler tests with a leader switch, concurrent run test, API forwarding test.

### AC-004 Admin Backups surface

- **Given** an admin and a non-admin
- **When** they open `/backups` and call the backup API
- **Then** the admin sees enabled state, destination without secrets, last success/error, next run, size/checksum and history, and can run now; the non-admin receives `403`.
- Evidence: API role-matrix test, browser pass and screenshot; audit assertion for `backup_run`.

### AC-005 Offline restore

- **Given** a verified backup and the matching key
- **When** the operator restores into a fresh data directory and starts the backend
- **Then** the data is readable and byte-identical, the source data directory held no plaintext, and a bad checksum, schema or key is refused.
- Evidence: automated restore drill, negative cases, `/readyz` check.

### AC-006 Security invariants

- **Given** a configured backup
- **When** it runs and its status is inspected
- **Then** the key is absent from S3, credentials are absent from UI/API/logs, audit events carry no values, and the documented bucket policy uses least privilege.
- Evidence: object/log scans, response inspection, config redaction test, docs review.

### AC-008 TLS compatibility for internal endpoints

- **Given** an S3-compatible endpoint whose certificate chain the client does not trust
- **When** the operator configures a custom CA or explicitly enables `insecure_skip_verify`
- **Then** backups and restore work with the custom CA; the insecure opt-in works, is off by default, is visible in the redacted configuration, and the UI/docs warn that it removes MITM protection.
- Evidence: a TLS test with a self-signed endpoint, config redaction test, docs review.

### AC-007 Retention and operations

- **Given** the Helm chart, compose setup and runbook
- **When** an operator enables backups
- **Then** lifecycle/retention, TLS/CA, least-privilege permissions and the key-separation warning are documented, and MinIO provides a local smoke path.
- Evidence: docs review, `helm lint`, compose/MinIO smoke.

## Assumptions

- The target supports the S3 API (PutObject/GetObject/ListObjectsV2, multipart, SSE-S3) and static credentials supplied through a Secret; IRSA is not required.
- One logical object per run is sufficient; datasets fit the configured timeout and multipart limits.
- Restore targets a fresh data directory for a single-node deployment; three-node topology recovery stays the existing PVC/re-bootstrap procedure.
- Defaults: daily at `02:00 UTC`, 30-day lifecycle retention, SSE `AES256`, gzip compression, no application deletes.
- The backup includes identities and token hashes; after restore, existing tokens continue to work until revoked.
- The UI/API provide status and **Run now**; schedule and credentials are config-only.
- A custom CA is preferred for internal endpoints; `insecure_skip_verify` is an explicit escape hatch for broken internal certificate chains and is off unless configured.

## Edge Cases

- S3 unreachable, TLS/CA failure, timeout, partial multipart upload, or credential expiry: abort, mark the run failed, retry next schedule, keep the service ready.
- Concurrent schedule and **Run now**: single-flight refuses the second run.
- Leader change mid-run: abort; the new leader schedules the next attempt.
- Empty store: a valid snapshot with no projects and only identities/meta.
- Corrupt object, checksum mismatch, unsupported schema or wrong key: restore aborts before replacing state.
- Very large snapshot: multipart upload and bounded memory via a temporary file; timeout is configurable.
- Object-key collision: cluster/store id plus timestamp and run id keep keys unique.
- Clock skew or DST: schedule is evaluated in UTC.
- Non-admin opens `/backups` directly: redirect/403; API always enforces admin.

## Success Criteria

- SC-001 A scheduled backup does not pause API reads/writes or fail readiness.
- SC-002 A 1 GiB encrypted snapshot completes within the configured timeout and is restorable in the documented drill.
- SC-003 A manual run is visible in status within one second of acceptance and audited.

## Open Questions

- Should v1 restore also rebuild a three-node Raft cluster from the logical snapshot, or is a fresh single-node restore sufficient while topology recovery stays the existing PVC/re-bootstrap procedure?
- Is MinIO the required S3-compatible smoke target for v1, or must Cloudflare R2/another provider also be exercised?

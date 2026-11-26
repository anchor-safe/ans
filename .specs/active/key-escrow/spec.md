# Age-Encrypted Key Escrow

## Scope Snapshot

- In scope: wrap the keyset with an age recipient, upload it to a separate S3-compatible bucket with separate credentials, expose admin status/run-now, and unwrap it explicitly during offline restore.
- Out of scope: KMS/Vault wrapping, key rotation, automatic key fetch by a running server, UI editing of the recipient or credentials, and escrow in the data-backup bucket.

## Goal

Close the backup recovery gap without putting the key next to the data: the backend stores an age-encrypted keyset in an isolated bucket, while the age identity stays offline or in a separate secret manager. Success is visible when the escrow object exists with the same key fingerprint as the data backup, and `restore --key-escrow` can unwrap it and read the restored value without ever exposing the key in S3, logs or the UI.

## Primary User Flow

1. Starting point: the operator configures a public age recipient and a separate S3-compatible bucket/credentials for escrow.
2. Main interaction: the leader wraps the keyset to the recipient, uploads `master.key.age` plus a manifest, and can repeat this with **Escrow now**.
3. Outcome: the Backups page shows the escrow status and fingerprint; restore can use the escrow object plus the age identity.
4. Failure/fallback: escrow failure is visible but does not fail readiness; a wrong identity, tampered object or missing manifest is refused.

## MVP Slice

- Age wrap + separate-bucket upload + status: AC-001 through AC-003.
- Restore with explicit escrow and security evidence: AC-004 through AC-006.

## Scope

- New `internal/keyescrow` package: age wrap/unwrap, manifest, service, status.
- Config, API, Backups UI section, restore CLI, Helm/compose and docs.
- Reuse `backup.S3`, `backup.KeyFingerprint` and the existing backup manifest fingerprint.
- No change to data snapshots or the store schema.

## Context

- The keyset is a Tink keyset file on disk; the backend is the only component allowed to hold it.
- Data backups already carry a `key_sha256` fingerprint but never the key. Key escrow is a separate object set and destination.
- age is public-key encryption: the server needs only the recipient to encrypt; the private identity is needed only for restore.
- The existing `backup.S3` client already supports S3-compatible endpoints, path-style, CA and the explicit insecure-TLS opt-in.
- The key is static in this release; a changed keyset is detected by fingerprint and re-escrowed.
- Escrow runs on the Raft leader only; followers forward manual runs.

## Requirements

- RQ-001 Key escrow MUST be opt-in and off by default; it MUST require an age recipient and a separate S3 bucket/credentials.
- RQ-002 The backend MUST wrap the keyset with the configured age recipient and upload ciphertext plus a manifest; no plaintext key or private identity may be uploaded.
- RQ-003 The escrow destination MUST be separately configurable (endpoint, bucket, prefix, region, TLS/CA, insecure opt-in, credentials) and MUST NOT require the data-backup credentials.
- RQ-004 Escrow MUST run on the Raft leader when the store identity is available, MUST be single-flight, and MUST skip the upload when the existing manifest already matches the keyset fingerprint.
- RQ-005 The Backups surface MUST show escrow status, last result and key fingerprint; **Escrow now** MUST be admin-only and audited.
- RQ-006 Restore MUST accept an explicit `--key-escrow` mode with an age identity file and a `--key-out` path, write the unwrapped key with `0600`, verify its fingerprint against the data manifest, and then restore.
- RQ-007 The age identity MUST stay outside S3 and outside the running server; it MUST NOT appear in UI, API responses, logs or audit.
- RQ-008 Escrow failure MUST NOT fail readiness; it MUST be visible as status/error and retryable.
- RQ-009 Helm/compose and docs MUST use a separate bucket and Secret/credentials; key rotation remains out of scope.
- RQ-010 The data backup format, store schema and existing restore without escrow MUST remain unchanged.

## Out of Scope

- AWS KMS, Vault Transit or other wrapping backends; age only in v1.
- Master-key rotation and historical key versions.
- A running server fetching or unwrapping its own key from escrow.
- UI editing of the age recipient, escrow bucket or credentials.
- Escrowing anything other than the current keyset.
- Automatic three-node topology restore.

## Acceptance Criteria

### AC-001 Escrow upload

- **Given** an enabled escrow config with a public age recipient and a separate bucket
- **When** the leader starts or an admin presses **Escrow now**
- **Then** an age-encrypted `master.key.age` and manifest appear in the escrow bucket, the manifest fingerprint matches the keyset, and no plaintext key is present.
- Evidence: object inspection, age decrypt test, fingerprint assertion.

### AC-002 Separate destination and access

- **Given** separate escrow and data-backup credentials
- **When** escrow and data backups run
- **Then** each client reaches only its own bucket, and the data-backup credentials cannot read the escrow object.
- Evidence: config tests and documented bucket policy/least privilege.

### AC-003 Idempotence and key changes

- **Given** an existing escrow manifest with the current fingerprint
- **When** escrow runs again
- **Then** it skips the upload; if the keyset changes, it uploads a new object/manifest and reports the new fingerprint.
- Evidence: service test with unchanged and changed keysets.

### AC-004 Restore with escrow

- **Given** a data backup and its escrow object
- **When** the operator runs `restore --key-escrow --age-identity-file ... --key-out ...`
- **Then** the key is unwrapped to a `0600` file, its fingerprint matches the data manifest, and the restored data is readable; a wrong identity, tampered object or missing manifest is refused.
- Evidence: end-to-end restore test with a wrong-identity negative case.

### AC-005 Admin surface

- **Given** an admin and a scoped user
- **When** they open the Backups page or call the escrow API
- **Then** the admin sees status, last result and fingerprint and can run escrow; the scoped user gets `403`; no key or identity is shown.
- Evidence: API role matrix, browser pass and audit assertion.

### AC-006 Security invariants

- **Given** a configured escrow run
- **When** objects, logs, audit and API responses are inspected
- **Then** the private age identity never reaches the server or S3, the keyset plaintext is absent, and readiness is unchanged by an escrow failure.
- Evidence: object/log scan, redaction test, readiness test.

### AC-007 Operations

- **Given** Helm and compose configurations
- **When** escrow is enabled
- **Then** a separate bucket, Secret/credentials and recipient are documented; MinIO provides a local smoke path and the lifecycle/retention warning remains.
- Evidence: `helm lint`, compose smoke and docs review.

## Assumptions

- age X25519 is the v1 wrapper; the recipient is public config, the identity is operator-held.
- The escrow bucket is separate from the data bucket and has its own credentials and least-privilege policy.
- One current keyset is escrowed at a stable `<store-id>/master.key.age` path, with a manifest next to it.
- The server only needs the public recipient; restore is the only component that reads the identity.
- Escrow is best-effort and does not gate readiness or serve requests.
- The data backup's `key_sha256` remains the authority for restore; escrow must match it.

## Edge Cases

- Invalid age recipient or identity: configuration/restore error with no upload.
- Existing escrow with the same fingerprint: skip; changed keyset: replace/upload new manifest.
- S3 unavailable or unauthorized: status error, readiness stays ready, retry later.
- Concurrent startup/manual escrow: single-flight.
- Store identity not initialized yet: skip with a status message and retry.
- Restore with an existing `--key-out` file: refuse rather than overwrite.
- Tampered age object or manifest: decrypt/checksum/fingerprint refusal before writing data.

## Open Questions

- none

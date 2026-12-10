# Keyset rotation and retirement

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/module-context/context.md, internal/api/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: additive Tink keyset rotation, online re-encryption through the Raft leader, backup key-ID lineage, safe key retirement, operator CLI and docs.
- Out of scope: KMS/TPM auto-unseal, manual seal/unseal, online keyset distribution, per-env keys, cross-cluster key management.

## Goal

An operator can add a new primary key without losing access to existing ciphertext, re-encrypt the store so the old key is no longer needed, keep old backups restorable while old keys remain, and retire a key only when live data and backup inventory prove it is unused.

## Requirements

- RQ-001 `ans-backend key rotate` adds an AES-256-GCM key, makes it primary, preserves old keys and writes the keyset atomically at mode `0600`.
- RQ-002 `ans-backend key info` reports primary and all key IDs without key material.
- RQ-003 `POST /v1/keys/reencrypt` is admin-only, leader-forwarded and asynchronous; it re-encrypts indexes and every secret record under the current primary key while value operations are frozen.
- RQ-004 `GET /v1/keys/status` reports current key IDs, primary ID, maintenance state and last re-encrypt result.
- RQ-005 Backup manifests record the Tink key IDs present at backup time; restore accepts a rotated keyset when every recorded ID is still present.
- RQ-006 Legacy backups without `key_ids` keep the existing full-keyset fingerprint check.
- RQ-007 Re-encryption is one-way: a failed run leaves the old key available and can be retried; no keyset rollback is attempted.
- RQ-008 `ans-backend key retire` removes a non-primary key only when it is absent from the live bbolt store and from every checked backup manifest; missing/legacy backup inventory requires `--force`.
- RQ-009 Key escrow continues to wrap the current keyset, including old keys, and is refreshed after rotation.
- RQ-010 Docs cover the offline key-file rotation, shared Secret update, all-node restart, maintenance re-encrypt and retirement checks.

## Non-Goals

- Automatic background deletion without an operator action.
- Online keyset distribution or changing keys without restarting nodes.
- Re-encrypting old backup objects; they remain restorable while their key IDs exist.
- KMS-backed keys or manual unseal.

## Acceptance Criteria

### AC-001 Additive rotation

- Why: new writes should use a new primary key without losing old data.
- **Given** a keyset and existing ciphertext, **When** `key rotate` runs, **Then** the keyset contains the old and new key IDs, the new ID is primary, and old ciphertext still decrypts.
- Evidence: crypto tests.

### AC-002 Backup lineage

- Why: rotation must not make existing backups useless.
- **Given** a backup manifest with the old key IDs, **When** the keyset is rotated and the old key remains, **Then** restore accepts the backup; if an ID is missing, restore fails.
- Evidence: backup/restore tests.

### AC-003 Re-encryption

- Why: the old key can only be retired after live records stop using it.
- **Given** a running leader with a rotated keyset, **When** an admin starts re-encryption, **Then** value routes return `503` until the job finishes, all project indexes and secrets are rewritten, and the encryption key ID is the new primary.
- Evidence: API test with a bbolt store and raw ciphertext check.

### AC-004 Retirement safety

- Why: deleting a key still used by live data or a backup is irreversible.
- **Given** a non-primary key still present in live data or a backup manifest, **When** `key retire` runs, **Then** it refuses; after re-encryption and complete inventory, it removes only that key.
- Evidence: crypto/CLI tests and a restore drill.

## Assumptions

- All nodes run the same rotated keyset before re-encryption begins; the operator updates the shared Secret and restarts them.
- The backend cannot write the Kubernetes key Secret; retirement remains an explicit operator command.
- A fresh backup is taken before rotation and retained until the operation is verified.
- Tink key IDs are non-secret and remain stable in ciphertext.

## Open Questions

none — decisions confirmed in the key-rotation grill.

# Key Escrow Object Contract

## Object layout

```
s3://<escrow-bucket>/<prefix>/<store-id>/master.key.age
s3://<escrow-bucket>/<prefix>/<store-id>/master.key.manifest.json
```

- The escrow bucket/prefix and credentials are separate from the data-backup bucket.
- The escrow path is stable for the current keyset; key rotation is out of scope.
- Objects are immutable per fingerprint; a changed keyset uploads a new manifest (same path is overwritten in v1).

## Manifest

```json
{
  "format_version": 1,
  "age_format": "age-x25519",
  "created_at": "2026-11-27T02:00:00Z",
  "store_id": "…",
  "recipient": "age1…",
  "object_key": "escrow/<store-id>/master.key.age",
  "size": 1234,
  "sha256": "hex",
  "key_sha256": "hex"
}
```

- `sha256` is the checksum of the age ciphertext.
- `key_sha256` is the fingerprint of the plaintext keyset and must match the data-backup manifest.
- `recipient` is public; the private age identity is never stored here.

## Rules

- The age identity is held outside S3 (offline, password manager, KMS-escrowed secret) and is required only for restore.
- The server that uploads the object only needs the public recipient.
- Restore refuses a missing manifest, checksum mismatch, wrong identity, unsupported format, or fingerprint mismatch.
- The escrow bucket has separate credentials from data backups; data-backup credentials must not read this prefix.
- No plaintext keyset, identity or token values appear in the object, manifest, logs or audit.
- Retention/versioning is an operator policy; the backend has no delete path for escrow objects.

# Backup Object Contract

## Object layout

```
s3://<bucket>/<prefix>/<cluster-id>/<YYYY>/<MM>/<DD>/<timestamp>-<run-id>.snapshot.json.gz
s3://<bucket>/<prefix>/<cluster-id>/<YYYY>/<MM>/<DD>/<timestamp>-<run-id>.manifest.json
```

- `<cluster-id>` is the replicated cluster id, or the store id for a single-node store.
- `<timestamp>` is UTC RFC 3339 basic format; `<run-id>` is a short random suffix.
- Objects are immutable. The backend never deletes them; retention is an S3 lifecycle policy.
- `prefix` and `bucket` are configuration, not user input.

## Manifest

```json
{
  "format_version": 1,
  "schema_version": 3,
  "app_version": "x.y.z",
  "created_at": "2026-11-27T02:00:00Z",
  "cluster_id": "…",
  "store_id": "…",
  "object_key": "…/12345678-abcd.snapshot.json.gz",
  "size": 123456,
  "sha256": "hex",
  "compression": "gzip",
  "sse": "AES256",
  "key_sha256": "hex",
  "applied_index": 42
}
```

- `sha256` is the checksum of the compressed snapshot object.
- `key_sha256` is the SHA-256 of the keyset file used by the installation; it detects the wrong key without storing key material.
- `applied_index` is the Raft applied index at snapshot time, or `0` for single-node.
- A manifest is written after the snapshot; an object with no manifest is an incomplete run and is ignored by restore/status.

## Snapshot document

```json
{
  "schema": 3,
  "meta": {
    "store_id": "…",
    "cluster_id": "…",
    "schema_version": 3
  },
  "projects": { "name": { "ciphertext": "…", "…": "…" } },
  "secrets": { "project/id": { "ciphertext": "…", "…": "…" } },
  "identities": { "id": { "id": "…", "name": "…", "bindings": {}, "token_hash": "…" } }
}
```

- `projects`/`secrets` hold the encrypted `model.Record` values; no plaintext value or encryption key is present.
- `identities` contains token hashes and authorization metadata, not tokens.
- `schema` is the existing logical snapshot schema (3). A breaking format change bumps `format_version` and is refused by older restores.

## Restore rules

- Download, verify the manifest checksum, format version, schema and keyset fingerprint before writing.
- Restore only into a fresh data directory; never into a live node.
- `--raft` writes the FSM bbolt layout for a fresh single-node Raft bootstrap; the default writes a single-node bbolt store. Three-node membership rebuild is a separate PVC/re-bootstrap procedure.
- Refuse a missing manifest, checksum mismatch, unknown schema, unsupported format or key fingerprint mismatch.
- The restored data directory is written atomically: temp file, fsync, rename.

## S3 permissions

- `s3:PutObject` on the configured prefix.
- `s3:GetObject` and `s3:ListBucket` for status/history and restore.
- No `s3:DeleteObject` in the backend role; lifecycle owns retention.
- SSE-S3 (`AES256`) by default; SSE-KMS is configuration.

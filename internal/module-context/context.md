# internal — Anchor Safe backend core

## Purpose

Owns everything except process wiring and CLI UX: the encrypted record format, the key, persistence, the HTTP contract, audit events, encrypted backups and key escrow. This is the only place allowed to hold or use the master key.

## Responsibilities

- Owns: `Record`/`Index`/`SecretDocument` formats and typed AAD, Tink keyset lifecycle, bbolt/Raft persistence, scoped identities, HTTP `/v1`, resolver grammar, audit, encrypted S3 backups, age key escrow, offline restore, application reference targeting and Argo refresh scheduling.
- Does not own: CLI UX (apart from `ans-backend restore`), process startup, Helm packaging, Argo CD integration, web UI, KMS/Vault wrappers, key rotation or automatic key fetch.

## How it works

- `model`: schema-4 `Index` maps environment names to metadata and secret names to opaque IDs/revisions/fields; `SecretDocument` holds the environment, in-memory values and the persisted ciphertext envelope. Owns name/ID regexes, caps and typed AAD.
- `crypto`: loads/creates the Tink keyset; additive rotation keeps old keys, re-encrypts through the API, and retirement removes only an explicitly unused key; `Encrypt` seals a document with AAD, `Decrypt` reverses it and re-validates project/revision.
- `store`: `ReadProject` verifies leadership and exposes a reader; `PutProject` is one index CAS plus secret puts/deletes; `authz.Store` keeps hash-only identities.
- `store/bbolt`: one file; `meta` store id, `projects` indexes, `secrets` `project/<opaque-id>`, identities/hash index. `ExportDocument`/`ImportDocument` round-trip backups.
- `store/raft`: replicated FSM on `store.db` plus `raft.db`/snapshots; its snapshot uses the shared backup document; export/import expose the same logical state.
- `config`: viper precedence flags > `ANS_*` env > file > defaults; `Redacted()` keeps the token and S3 secrets out of logs. `backup.*` and `key_escrow.*` have separate S3 destinations and env/Secret credentials.
- `authz`: `project` / `project/env` / `project/env/secret` bindings, additive viewer/editor, optional `default_viewer` baseline, deny-by-default, the explicit `can_register_apps` capability for refresh registration, identity kinds (`token`, `user`) and atomic identity update/delete audit on the replicated stores.
- `authn`: local user records linked one-to-one to an identity, Argon2id password hashing, lockout helpers, session tokens and the user/session store contract. Sessions are bearer tokens, replicated for HA, and excluded from S3 backups.
- `resolve`: canonical `ans:<project>/<secret>#<field>` and annotation-scoped `<secret#field>`, fail-closed substitution; `Collect` lets the plugin register refs before resolving.
- `api`: chi router with bearer auth, no-store, request id, project/env/secret/field, reveal, resolve, `POST /v1/applications/refs`, health/readiness and unauthenticated `/metrics`; admin-only `/v1/backups/*` and `/v1/key-escrow/*` via leader forwarding. Successful writes notify `internal/refresh` with value-free changes.
- `metrics`: Prometheus registry and value-free HTTP/readiness/audit metrics.
- `store/refindex` and the bbolt/Raft adapters persist a field-level `app_refs`/`field_refs` index; `store.ReferenceStore` is additive to `store.Store`.
- `refresh`: maps changes to applications, debounces, calls Argo `refresh=hard`, audits the final result and reconciles indexed apps at startup.
- `audit`: value-free events; `argo_refresh` adds application/app_namespace and never a value.
- `backup`: schema-4 document/manifest, gzip+checksum+key fingerprint, streaming export from one bbolt read transaction, S3 client, single-flight service with bounded `Close`, UTC leader-only scheduler.
- `keyescrow`: age X25519 wrap/unwrap, manifest, separate-bucket service/status, encrypted-key fetch for restore and a bounded async `Close`.
- `restore`: verifies manifest/checksum/schema/key fingerprint (or unwraps escrow first) and imports into a fresh bbolt or Raft-FSM directory; offline only.

## Key files

- `internal/model/model.go` — record/document types, validation, AAD.
- `internal/crypto/crypto.go` — keyset lifecycle and AEAD.
- `internal/store/bbolt/bbolt.go` — storage adapter/lock; `export.go` — backup import/export.
- `internal/store/raft/snapshot.go` — shared logical snapshot/export; `restore.go` — FSM import.
- `internal/backup/document.go`, `service.go`, `scheduler.go` — snapshot format, upload, leader-only schedule.
- `internal/keyescrow/age.go`, `service.go`, `fetch.go` — age wrap/unwrap, escrow upload and restore unlock.
- `internal/api/backups.go`, `keyescrow.go` — admin status/history/run-now handlers; `internal/restore/restore.go` — offline import.
- `internal/api/applications.go`, `changes.go` — reference registration and refresh change hooks.
- `internal/store/refindex/refindex.go` — app/field reference buckets.
- `internal/refresh/coordinator.go`, `argo.go`, `audit.go` — targeting, hard refresh and audit.

## Public contracts

- `store.Store` (`StoreID`, `ListProjects`, `ReadProject`, `PutProject`, `DeleteProject`, `Close`), `ProjectReader`, and `ErrNotFound`/`ErrRevisionConflict`.
- `store.ReferenceStore` (`UpsertAppRefs`, `DeleteAppRefs`, `AppsForField`, `AppsForSecret`, `AppsForProject`, `ListAppRefs`) and the normalized `project/env/secret#field` ref format.
- HTTP contract in the archived secret-core contracts; backup and key-escrow endpoints are additive admin-only routes.
- Snapshot/manifest contracts: the s3-backups `contracts/backup.md`; key escrow contract: the key-escrow `contracts/key-escrow.md`.
- Persisted format: `Record.v = 1`, `Index.Schema`/`SecretDocument.Schema = 3`, typed AAD `ans:v1|...`; schema 1/2 is rejected, no compatibility reader.

## Dependencies

`tink-crypto/tink-go/v2`, `go.etcd.io/bbolt`, `go-chi/chi/v5`, `spf13/viper`, `spf13/pflag`, `minio-go/v7`, `robfig/cron/v3`, `filippo.io/age`. No cross-repo dependencies.

## Consumed by

`cmd/ans-backend` (wires backups, escrow, refresh, and the `restore` subcommand), `cmd/ans` via `internal/client`, `test/leak`, `test/restore`, `test/e2e-kind` and the Helm/compose backup paths.

## Gotchas

- Write path is read-modify-write under `Server.mu`; one process per data dir due to the bbolt lock.
- Encrypt the index and every changed secret before the single `PutProject`; plaintext must never reach store, logs or audit.
- A decrypt failure sets `readyz=not_ready` with `key_mismatch`; it is a circuit breaker, not a per-request flag.
- Caps: 64 KiB per value, 1 MiB per index/secret/body; project metadata never includes values; one leadership check per `ReadProject`.
- Backups and escrow never include plaintext; data backup carries `key_sha256` and per-backup `key_ids`, escrow wraps the current keyset to a public age recipient. Keep the age identity and keyset backup separate from S3.
- Scheduled backups run only on the leader; the source is a consistent FSM/bbolt export, never a live file copy. Restore is offline into a fresh directory; three-node topology rebuild stays PVC/re-bootstrap.
- Key escrow uses a separate bucket/credentials; a changed keyset re-escrows over the stable `<store-id>/master.key.age` path (rotation is not implemented). Private age identity is restore-only.
- `internal/anchorage` is a separate process mode for keyset custody: Argon2id/AES-GCM envelope, `moored`/`underway`, peer tow and the age lifeboat. It never opens the value store; the Kubernetes Secret store and `--key-source=anchorage` land in the integration package.
- `insecure_skip_verify` disables S3 TLS checks, off by default; prefer a custom CA. SSE `none` is only for local MinIO. Backup retention is opt-in: after a successful upload the backend may delete complete snapshot/manifest pairs under the current cluster prefix, keeping `min_snapshots`.

## Entity metadata (0.9.0)

- `model.Index`, `EnvMeta` and `SecretMeta` carry optional `display_name`/`description`/`owner`/`tags` and actor/timestamp metadata; schema stays 4 and old records default display name to slug.
- `SecretMeta` metadata is preserved across field writes; `model.NormalizeTags`/validation helpers bound metadata safely.

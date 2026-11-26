# internal — Anchor Safe backend core

## Purpose

Owns everything except process wiring and CLI UX: the encrypted record format, the key, persistence, the HTTP contract and audit events. This is the only place allowed to hold or use the master key.

## Responsibilities

- Owns: `Record`/`Index`/`SecretDocument` formats and typed AAD, Tink keyset lifecycle, bbolt/Raft-backed persistence, scoped identities and authorization, HTTP `/v1` contract, resolver grammar, audit events, request validation, encrypted S3 backup snapshots and offline restore.
- Does not own: CLI UX (apart from the backend `restore` subcommand), process startup, Helm packaging, Argo CD integration, web UI, key escrow.

## How it works

- `model`: schema-3 `Index` maps secret names to opaque IDs/revisions/field names; `SecretDocument` holds one secret’s values. Both exist only in memory. `Record` is the persisted ciphertext envelope. Also owns name/ID regexes, size limits, `AADIndex` and `AADSecret` (kind + project + secret ID + revision).
- `crypto`: loads or creates the Tink keyset; `Encrypt` marshals a document, seals it with the AAD, and returns a record; `Decrypt` reverses it and re-validates project and revision.
- `store`: persistence contract. `ReadProject` verifies leadership once and exposes an index/secret reader; `PutProject` is one index CAS plus secret puts/deletes; `DeleteProject` removes the index and every secret. `authz.Store` persists identities with hash-only tokens.
- `store/bbolt`: single-file adapter; `meta` holds the store id, `projects` maps project name to index JSON, `secrets` maps `project/<opaque-id>` to secret JSON. The bbolt file lock enforces one writer. `ExportDocument`/`ImportDocument` round-trip the logical backup document.
- `store/raft`: replicated FSM with `store.db`, `raft.db` and snapshots; its snapshot uses the shared `backup.Document`, and `ExportDocument`/`ImportDocument` expose the same logical state.
- `store/storetest`: reusable contract suite plus an in-memory store used by tests.
- `config`: viper precedence flags > `ANS_*` env > file > defaults; `Redacted()` keeps the token and S3 secret out of logs. `backup.*` covers S3 endpoint, schedule, TLS/CA and the explicit insecure-TLS opt-in; S3 credentials are env/Secret only.
- `audit`: one JSON line per operation, no values; `ciphertext_sha256` only.
- `authz`: scope strings `project` and `project/secret`, additive viewer/editor roles, an opt-in `default_viewer` baseline for every project, and deny-by-default decisions.
- `resolve`: `ans:<project>/<secret>#<field>` (canonical wrapped form) and annotation-scoped `<secret#field>` parsing, ops and fail-closed substitution.
- `api`: chi router with bearer auth, `Cache-Control: no-store`, request id, project/secret/field handlers, filtered metadata reads, secret reveal, batch resolve, health and readiness. Admin-only `/v1/backups/*` exposes status, history and run-now through the leader-forwarding group.
- `backup`: schema-3 logical `Document` (encrypted records, identities, meta), manifest+checksum+key fingerprint, gzip temp archive, S3-compatible client, single-flight service and UTC leader-only cron scheduler. It contains ciphertext and token hashes, never the keyset.
- `restore`: verifies manifest/checksum/schema/key fingerprint, then imports into a fresh bbolt or Raft-FSM data directory. It is offline only and never exposed under `/v1`.

## Key files

- `internal/model/model.go` — record/document types, validation, AAD.
- `internal/crypto/crypto.go` — keyset lifecycle and AEAD.
- `internal/store/bbolt/bbolt.go` — storage adapter and lock.
- `internal/store/raft/snapshot.go` — shared logical snapshot and export.
- `internal/backup/document.go`, `service.go`, `scheduler.go` — snapshot format, upload service and leader-only scheduler.
- `internal/api/backups.go` — admin status/history/run-now handlers.
- `internal/restore/restore.go` — offline verify and import.
- `internal/api/projects.go`, `internal/api/secrets.go`, `internal/api/handlers.go` — project/secret/field handlers, resolve and audit.

## Public contracts

- `store.Store` (`StoreID`, `ListProjects`, `ReadProject`, `PutProject`, `DeleteProject`, `Close`), `ProjectReader`, and `ErrNotFound`/`ErrRevisionConflict`.
- HTTP contract in the archived secret-core contracts; error codes are part of it. Backup endpoints are additive admin-only routes.
- `backup.Document`/`Manifest` and the object layout in the s3-backups `contracts/backup.md`; `backup.Service`/`Scheduler` and `restore.Options` are the Go seams.
- Persisted format: `Record.v = 1`, `Index.Schema`/`SecretDocument.Schema = 3`, typed AAD `ans:v1|...|index|...` and `ans:v1|...|secret|<id>|...`. Schema 1/2 is rejected with `ErrSchemaUnsupported`; there is no compatibility reader.

## Dependencies

`tink-crypto/tink-go/v2`, `go.etcd.io/bbolt`, `go-chi/chi/v5`, `spf13/viper`, `spf13/pflag`, `minio-go/v7`, `robfig/cron/v3`. No cross-repo dependencies.

## Consumed by

`cmd/ans-backend` (wires everything, including the backup service and restore subcommand), `cmd/ans` via `internal/client`, `test/leak`, `test/restore` and the Helm/compose backup paths.

## Gotchas

- Write path is read-modify-write under `Server.mu`; still only one process per data directory because of the bbolt lock.
- Encrypt the index and every changed secret before the single `PutProject` transaction; plaintext must never reach the store, logs or audit. An index/secret pair must be written together.
- A decrypt failure sets `readyz` to `not_ready` with `key_mismatch`; it is a circuit breaker, not a per-request flag.
- One field write rewrites one secret plus the small index; caps are 64 KiB per value and 1 MiB per index/secret/body. Project reads return names only; values require a secret reveal. `ReadProject` performs one leadership check per request.
- Any Raft adapter must pass `storetest` unchanged and keep plaintext out of the log.
- Backups never include the keyset; the manifest carries only a key fingerprint. Keep the key in a separate system.
- Scheduled backups run only on the Raft leader; the source is a consistent FSM/bbolt export, never a live file copy. Restore is offline into a fresh directory; three-node membership rebuild stays the PVC/re-bootstrap procedure.
- `insecure_skip_verify` disables S3 TLS checks and is off by default; prefer a custom CA. SSE `none` is only for local MinIO.
- Retention is bucket lifecycle; the backend has no `DeleteObject` path.

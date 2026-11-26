# internal — Anchor Safe backend core

## Purpose

Owns everything except process wiring and CLI UX: the encrypted record format, the key, persistence, the HTTP contract and audit events. This is the only place allowed to hold or use the master key.

## Responsibilities

- Owns: `Record`/`Index`/`SecretDocument` formats and typed AAD, Tink keyset lifecycle, bbolt/Raft-backed persistence, scoped identities and authorization, HTTP `/v1` contract, resolver grammar, audit events, request validation.
- Does not own: CLI commands, process startup, Helm packaging, Argo CD integration, web UI.

## How it works

- `model`: schema-3 `Index` maps secret names to opaque IDs/revisions/field names; `SecretDocument` holds one secret’s values. Both exist only in memory. `Record` is the persisted ciphertext envelope. Also owns name/ID regexes, size limits, `AADIndex` and `AADSecret` (kind + project + secret ID + revision).
- `crypto`: loads or creates the Tink keyset; `Encrypt` marshals a document, seals it with the AAD, and returns a record; `Decrypt` reverses it and re-validates project and revision.
- `store`: persistence contract. `ReadProject` verifies leadership once and exposes an index/secret reader; `PutProject` is one index CAS plus secret puts/deletes; `DeleteProject` removes the index and every secret. `authz.Store` persists identities with hash-only tokens.
- `store/bbolt`: single-file adapter; `meta` holds the store id, `projects` maps project name to index JSON, `secrets` maps `project/<opaque-id>` to secret JSON. The bbolt file lock enforces one writer.
- `store/storetest`: reusable contract suite plus an in-memory store used by tests.
- `config`: viper precedence flags > `ANS_*` env > file > defaults; `Redacted()` keeps the token out of logs.
- `audit`: one JSON line per operation, no values; `ciphertext_sha256` only.
- `authz`: scope strings `project` and `project/secret`, additive viewer/editor roles, an opt-in `default_viewer` baseline for every project, and deny-by-default decisions.
- `resolve`: `ans:<project>/<secret>#<field>` (canonical wrapped form) and annotation-scoped `<secret#field>` parsing, ops and fail-closed substitution.
- `api`: chi router with bearer auth, `Cache-Control: no-store`, request id, project/secret/field handlers, filtered metadata reads, secret reveal, batch resolve, health and readiness.

## Key files

- `internal/model/model.go` — record/document types, validation, AAD.
- `internal/crypto/crypto.go` — keyset lifecycle and AEAD.
- `internal/store/bbolt/bbolt.go` — storage adapter and lock.
- `internal/api/router.go` — options, middleware order, route table.
- `internal/api/projects.go`, `internal/api/secrets.go`, `internal/api/handlers.go` — project/secret/field handlers, resolve and audit.
- `internal/api/validation.go` — shared 400/413 mapping.

## Public contracts

- `store.Store` (`StoreID`, `ListProjects`, `ReadProject`, `PutProject`, `DeleteProject`, `Close`), `ProjectReader`, and `ErrNotFound`/`ErrRevisionConflict`.
- HTTP contract in `.specs/active/secret-core/contracts/api.md`; error codes are part of it.
- Persisted format: `Record.v = 1`, `Index.Schema`/`SecretDocument.Schema = 3`, typed AAD `ans:v1|...|index|...` and `ans:v1|...|secret|<id>|...`. Schema 1/2 is rejected with `ErrSchemaUnsupported`; there is no compatibility reader.

## Dependencies

`tink-crypto/tink-go/v2`, `go.etcd.io/bbolt`, `go-chi/chi/v5`, `spf13/viper`, `spf13/pflag`. No cross-repo dependencies.

## Consumed by

`cmd/ans-backend` (wires everything), `cmd/ans` via `internal/client`, `test/leak` and `test/restore`.

## Gotchas

- Write path is read-modify-write under `Server.mu`; still only one process per data directory because of the bbolt lock.
- Encrypt the index and every changed secret before the single `PutProject` transaction; plaintext must never reach the store, logs or audit. An index/secret pair must be written together.
- A decrypt failure sets `readyz` to `not_ready` with `key_mismatch`; it is a circuit breaker, not a per-request flag.
- One field write rewrites one secret plus the small index; caps are 64 KiB per value and 1 MiB per index/secret/body. Project reads return names only; values require a secret reveal. `ReadProject` performs one leadership check per request.
- Any Raft adapter must pass `storetest` unchanged and keep plaintext out of the log.

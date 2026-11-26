# internal — Anchor Safe backend core

## Purpose

Owns everything except process wiring and CLI UX: the encrypted record format, the key, persistence, the HTTP contract and audit events. This is the only place allowed to hold or use the master key.

## Responsibilities

- Owns: `Record`/`Document` format and AAD, Tink keyset lifecycle, bbolt/Raft-backed persistence, scoped identities and authorization, HTTP `/v1` contract, resolver grammar, audit events, request validation.
- Does not own: CLI commands, process startup, Helm packaging, Argo CD integration, web UI.

## How it works

- `model`: schema-2 `Document` holds `secrets`, each with fields and its own revision; it exists only in memory. `Record` is the persisted ciphertext envelope (`v`, `alg`, `revision`, `ciphertext`). Also owns name regexes, size limits and `AAD = ans:v1|<store_id>|<project>|<revision>`.
- `crypto`: loads or creates the Tink keyset; `Encrypt` marshals a document, seals it with the AAD, and returns a record; `Decrypt` reverses it and re-validates project and revision.
- `store`: persistence contract. `PutProject` is compare-and-swap on `revision` (`0` means "must not exist"); `DeleteProject` removes the record. `authz.Store` persists identities with hash-only tokens.
- `store/bbolt`: single-file adapter; `meta` bucket holds the store id, `projects` maps name to record JSON. The bbolt file lock enforces one writer.
- `store/storetest`: reusable contract suite plus an in-memory store used by tests.
- `config`: viper precedence flags > `ANS_*` env > file > defaults; `Redacted()` keeps the token out of logs.
- `audit`: one JSON line per operation, no values; `ciphertext_sha256` only.
- `authz`: scope strings `project` and `project/secret`, additive viewer/editor roles, deny-by-default decisions.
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

- `store.Store` (`StoreID`, `ListProjects`, `GetProject`, `PutProject`, `DeleteProject`, `Close`) and `ErrNotFound`/`ErrRevisionConflict`.
- HTTP contract in `.specs/active/secret-core/contracts/api.md`; error codes are part of it.
- Persisted format: `Record.v = 1`, `Document.schema = 2`, AAD prefix `ans:v1`. A schema-1 document is rejected with `ErrSchemaUnsupported`; there is no compatibility reader.

## Dependencies

`tink-crypto/tink-go/v2`, `go.etcd.io/bbolt`, `go-chi/chi/v5`, `spf13/viper`, `spf13/pflag`. No cross-repo dependencies.

## Consumed by

`cmd/ans-backend` (wires everything), `cmd/ans` via `internal/client`, `test/leak` and `test/restore`.

## Gotchas

- Write path is read-modify-write under `Server.mu`; still only one process per data directory because of the bbolt lock.
- Encrypt before `PutProject`; plaintext must never reach the store, logs or audit.
- A decrypt failure sets `readyz` to `not_ready` with `key_mismatch`; it is a circuit breaker, not a per-request flag.
- Whole-project rewrite on every field or secret change; caps are 64 KiB per value and 1 MiB per document/body. Project reads return secret/field names only; values require a secret reveal.
- Any Raft adapter must pass `storetest` unchanged and keep plaintext out of the log.

# internal — Anchor Safe backend core

## Purpose

Owns everything except process wiring and CLI UX: the encrypted record format, the key, persistence, the HTTP contract and audit events. This is the only place allowed to hold or use the master key.

## Responsibilities

- Owns: `Record`/`Document` format and AAD, Tink keyset lifecycle, bbolt persistence, HTTP `/v1` contract, audit events, request validation.
- Does not own: CLI commands, process startup, replication (planned: `raft-ha`), Helm packaging, Argo CD integration, web UI.

## How it works

- `model`: `Document` is plaintext and exists only in memory; `Record` is the persisted ciphertext envelope (`v`, `alg`, `revision`, `ciphertext`). Also owns name regexes, size limits and `AAD = ans:v1|<store_id>|<project>|<revision>`.
- `crypto`: loads or creates the Tink keyset; `Encrypt` marshals a document, seals it with the AAD, and returns a record; `Decrypt` reverses it and re-validates project and revision.
- `store`: persistence contract. `PutProject` is compare-and-swap on `revision` (`0` means "must not exist"), which keeps the contract deterministic for a future Raft state machine.
- `store/bbolt`: single-file adapter; `meta` bucket holds the store id, `projects` maps name to record JSON. The bbolt file lock enforces one writer.
- `store/storetest`: reusable contract suite plus an in-memory store used by tests.
- `config`: viper precedence flags > `ANS_*` env > file > defaults; `Redacted()` keeps the token out of logs.
- `audit`: one JSON line per operation, no values; `ciphertext_sha256` only.
- `api`: chi router with bearer auth, `Cache-Control: no-store`, request id, and handlers for put/get/delete field, list/reveal project, batch resolve, health and readiness.

## Key files

- `internal/model/model.go` — record/document types, validation, AAD.
- `internal/crypto/crypto.go` — keyset lifecycle and AEAD.
- `internal/store/bbolt/bbolt.go` — storage adapter and lock.
- `internal/api/router.go` — options, middleware order, route table.
- `internal/api/handlers.go` — business handlers and audit emission.
- `internal/api/validation.go` — shared 400/413 mapping.

## Public contracts

- `store.Store` (`StoreID`, `ListProjects`, `GetProject`, `PutProject`, `Close`) and `ErrNotFound`/`ErrRevisionConflict`.
- HTTP contract in `.specs/active/secret-core/contracts/api.md`; error codes are part of it.
- Persisted format: `Record.v = 1`, `Document.schema = 1`, AAD prefix `ans:v1`. Changing either requires a migration.

## Dependencies

`tink-crypto/tink-go/v2`, `go.etcd.io/bbolt`, `go-chi/chi/v5`, `spf13/viper`, `spf13/pflag`. No cross-repo dependencies.

## Consumed by

`cmd/ans-backend` (wires everything), `cmd/ans` via `internal/client`, `test/leak` and `test/restore`.

## Gotchas

- Write path is read-modify-write under `Server.mu`; still only one process per data directory because of the bbolt lock.
- Encrypt before `PutProject`; plaintext must never reach the store, logs or audit.
- A decrypt failure sets `readyz` to `not_ready` with `key_mismatch`; it is a circuit breaker, not a per-request flag.
- Whole-project rewrite on every field change; caps are 64 KiB per value and 1 MiB per document/body.
- Any Raft adapter must pass `storetest` unchanged and keep plaintext out of the log.

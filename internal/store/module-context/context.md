# internal/store — persistence contracts

## Purpose

Define the storage contracts and sentinel errors shared by bbolt and Raft, plus
the reusable contract suite and in-memory test backend.

## Responsibilities

- Owns: `Store`, `ProjectReader`, `AuditStore`, additive `ReferenceStore`,
  `AppRef`/ref normalization, store errors and contract tests.
- Does not own: encryption, HTTP or Argo refresh execution.

## How it works

- `Store` is the project index/secret contract; `PutProject` is atomic.
- `AuditStore` appends/list/prunes the replicated value-free audit log.
- `ReferenceStore` records application/source→field links and supports field,
  secret and project lookup; empty refs clear a source.
- `AuditedStore` applies a project put/delete and its audit events in one
  transaction; `ErrAuditUnavailable` means the mutation rolled back.
- `bbolt` and `raft` implement all three; `storetest.Memory` implements them for
  API and refresh tests.

## Key files

- `store.go` — contracts, errors, `AppRef`, ref normalization.
- `storetest/storetest.go`, `storetest/refs.go` — in-memory backend and contracts.
- `bbolt/refs.go`, `raft/refs.go`, `refindex/refindex.go` — reference index.

## Contracts

- `ErrNotFound`, `ErrRevisionConflict`, `ErrUnavailable`, `ErrNotInitialized`,
  `ErrInvalidReference`.
- Refs are canonical `project/env/secret#field`; names use model validation.
- The index is derivative metadata, replicated and included in backups.

## Gotchas

- Never store plaintext; reference records contain names only.
- Upsert replaces refs atomically per application source; no write when unchanged.
- Multi-source apps need the source repo/path in the key.
- `AppRef.Validate` rejects control characters and caps namespace/name/repo/path/
  revision lengths; `AppRefKey` uses NUL separators and relies on that validation.

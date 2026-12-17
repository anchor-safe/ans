# internal/store — persistence contracts

## Purpose

Define the storage contracts and sentinel errors shared by bbolt and Raft, plus
the reusable contract suite and in-memory test backend.

## Responsibilities

- Owns: `Store`, `ProjectReader`, `AuditStore`, additive `ReferenceStore`,
  generic `AppRef` usage records/ref normalization, store errors and contract tests.
- Does not own: encryption, HTTP or Argo refresh execution.

## How it works

- `Store` is the project index/secret contract; `PutProject` is atomic.
- `AuditStore` appends/list/prunes the replicated value-free audit log.
- `ReferenceStore` records consumer/source→field links (Argo, Ansible, GitLab, other) and supports field, secret and project lookup; empty refs clear a source. `AppRef` adds optional `kind`, `owner`, `registered_by`; empty kind reads as `argocd`. Legacy/argocd keys keep the 4-part form; other kinds are kind-prefixed in `Key()`.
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
- Refs are canonical `project/env/secret#field`; names use model validation. Generic usages require kind/name; `argocd` still requires namespace; owner/registered_by are bounded and control-char-free.
- The index is derivative metadata, replicated and included in backups.

## Gotchas

- Never store plaintext; reference records contain names only.
- Upsert replaces refs atomically per application source; no write when unchanged.
- Multi-source apps need the source repo/path in the key.
- `AppRef.Validate` rejects control characters and caps namespace/name/repo/path/
  revision lengths; `AppRefKey` uses NUL separators and relies on that validation.

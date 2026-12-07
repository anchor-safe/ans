# internal/store/refindex — Application reference index

## Purpose

Own the bbolt buckets and key layout for the field-level application reference
index shared by the single-node and Raft stores.

## Responsibilities

- Owns: `app_refs`/`field_refs` buckets, transactional upsert/diff/delete,
  field/secret/project lookups, export/import and clear.
- Does not own: HTTP, refresh scheduling or secret values.

## How it works

- `app_refs` stores JSON `store.AppRef` by `<ns>/<name>/<repo>/<path>` with NUL
  separators.
- `field_refs` stores `<project>\0<secret>\0<field>\0<app-key>` links.
- `Put` removes old links, writes new refs and deletes the source on empty refs.
- Secret/project lookups scan the field bucket by prefix.

## Gotchas

- Keys are not user-facing; keep NUL separators stable.
- Only write when refs change; registration is per render.
- The index is derivative metadata and carries no plaintext.
- Backup/snapshot inclusion is handled by the store adapters.

# internal/store/backupdoc — streaming schema-3 document

## Purpose

Stream the schema-3 backup document directly from a bbolt read transaction so
snapshots and backups do not hold the whole store in memory.

## Responsibilities

- Owns: `Write`, `Buckets` and the JSON field order for `schema`, `meta`,
  `projects`, `secrets`, `identities`, `audit`, `app_refs`.
- Does not own: bucket lifecycle, archive compression, manifests or restore.

## How it works

- The caller opens one consistent bbolt read transaction and passes its bucket
  names plus `backup.Meta`.
- Records are copied one at a time; map keys are JSON-quoted, values are the
  already-serialized records.
- `ctx` is checked per record so shutdown can cancel a long export.

## Key files

- `stream.go` — writer and bucket contract.

## Contracts

- Output must decode into `backup.Document` and pass `Document.Validate`.
- Field names and empty map/array shapes must stay schema-3 compatible.

## Gotchas

- The caller owns the transaction and must keep it open for the write duration.
- Never add plaintext or re-encode records; values are written verbatim.
- Audit bucket iteration must stay in increasing key order.

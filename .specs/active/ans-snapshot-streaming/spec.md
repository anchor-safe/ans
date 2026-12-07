# Snapshot Streaming: Bounded-Memory Export and Restore Guard

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/store/raft/module-context/context.md, internal/backup/module-context/context.md, cmd/module-context/context.md

## Scope Snapshot

- In scope: stream the existing schema-3 snapshot JSON from bbolt/Raft to a writer, use that path for Raft snapshots and S3 backups, and cap decompressed restore size.
- Out of scope: chunked multi-object backups, a new snapshot schema, streaming restore into bbolt, and changing the archive/manifest layout.

## Goal

A backup or Raft snapshot no longer materializes the entire encrypted store as `backup.Document` in memory. The leader streams records from a consistent bbolt read transaction into gzip and only the manifest/key metadata stays small. Restore rejects an archive whose decompressed document would exceed the configured limit instead of exhausting memory.

## Context

- `FSM.export` loads every project, secret, identity, audit event and app ref into maps before `Snapshot`/backup.
- `backup.Service` serializes that document to a temp gzip file; the chart memory limit is 256 MiB.
- `FSM.Snapshot` captures state at `Snapshot()` time; streaming from a later read could replay already-applied audit events.
- `backup.ReadDocument` decompresses and decodes the whole document; large restores can OOM.
- The schema-3 JSON shape is a public restore contract; streaming must keep it byte-compatible in structure.

## Requirements

- RQ-001 Add a streaming writer that emits the schema-3 `backup.Document` JSON directly from bbolt buckets (projects, secrets, identities, audit, app_refs, meta).
- RQ-002 `FSM.StreamDocument(ctx, w)` and `bbolt.Store.StreamDocument(ctx, w)` use a consistent read transaction and return the document meta.
- RQ-003 Raft `FSM.Snapshot` opens one read transaction, `Persist` streams it, and `Release` rolls it back; the snapshot index stays consistent with the captured transaction.
- RQ-004 The backup service uses a `StreamingSnapshotSource` when the source implements it, writing gzip through a temp file; the existing `SnapshotSource` path remains for tests/other callers.
- RQ-005 Restore enforces a configurable maximum decompressed document size (default 1 GiB) and fails before applying anything.
- RQ-006 Existing schema-3 archives, Raft snapshots and restore drills remain compatible.

## Non-Goals

- A chunked archive format or manifest changes.
- Streaming restore into bbolt/FSM.
- Backup encryption changes or key rotation.

## Acceptance Criteria

### AC-001 Streaming document is schema-compatible

- **Given** a store with projects, secrets, identities, audit and app refs
- **When** `StreamDocument` writes to a buffer
- **Then** the buffer decodes into a valid `backup.Document` equal in content to `ExportDocument`.
- Evidence: round-trip test and `Document.Validate`.

### AC-002 Raft snapshot streams consistently

- **Given** a Raft FSM with applied state
- **When** `Snapshot` and `Persist` run
- **Then** the snapshot restores the same state and does not build a full document in memory.
- Evidence: existing snapshot round-trip test plus a streaming assertion.

### AC-003 Backup service uses streaming

- **Given** a source implementing `StreamingSnapshotSource`
- **When** a backup runs
- **Then** the uploaded archive contains the same schema-3 document and the service does not call `Snapshot()`.
- Evidence: service test with a streaming source that fails if `Snapshot` is called.

### AC-004 Restore size guard

- **Given** an archive whose decompressed document exceeds the configured limit
- **When** restore verifies/reads it
- **Then** it returns an error before importing any record.
- Evidence: `ReadDocumentLimit`/restore test.

### AC-005 Regression safety

- **Given** the full suite
- **When** the package is complete
- **Then** existing backup, restore, Raft, leak and e2e expectations still pass.
- Evidence: `go test -race ./...`, `go vet`, `staticcheck`, `govulncheck`, `helm lint`.

## Assumptions

- The schema-3 JSON remains the on-the-wire/archive format; only the writer changes.
- A held bbolt read transaction is acceptable for the duration of local snapshot/archive writing; S3 upload happens after the transaction closes.
- Restore remains offline and may still need memory up to the configured limit.

## Open Questions

- none

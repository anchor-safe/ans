# Snapshot Streaming Tasks

## Phase Contract

Inputs: `spec.md`, constitution, module contexts for `internal/store/raft`, `internal/backup`, `cmd`.
Outputs: streaming schema-3 document writer, Raft/backup integration, restore size guard, tests and docs.
Stop if: a change requires a new archive schema or a streaming restore implementation.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/store/raft/document.go`, `internal/store/bbolt/stream.go` | T1.1, T1.2 |
| `internal/store/raft/snapshot.go` | T2.1 |
| `internal/backup/archive.go`, `internal/backup/service.go` | T3.1 |
| `cmd/ans-backend/main.go` | T3.1 |
| `internal/backup/verify.go`, `internal/restore/restore.go` | T3.2 |
| tests | T1.1–T3.2, T4.1 |
| docs, module contexts, changelogs | T4.2 |

## Implementation Context

- MVP Goal: stream the existing schema-3 document from a consistent bbolt read transaction and cap restore size.
- Acceptance Boundaries: AC-001 — AC-005.
- Key Rules:
  - Streaming must preserve the schema-3 JSON field names and map/array shapes.
  - A Raft snapshot must correspond to the state at `Snapshot()` time, not a later write.
  - Restore fails before writing if the decompressed document exceeds the limit.
- Data/Domain Invariants:
  - No plaintext, keys or tokens enter the stream beyond what schema 3 already contains.
  - Audit IDs stay increasing; map keys stay raw store keys.
- Contracts/Protocols:
  - `StreamDocument(ctx, io.Writer) (backup.Meta, error)`.
  - `StreamingSnapshotSource.Stream(ctx, io.Writer) (backup.Meta, uint64, error)`.
  - Restore limit flag/default: `--max-bytes`, default 1 GiB.
- Proof Signals: document round-trip, Raft snapshot restore, streaming backup test, oversize restore test, full gates.
- Out of Scope: chunked archives, streaming restore, new schema version.

## Phase 1: Streaming Document Writer

Goal: emit the schema-3 document without building it in memory.

- [x] T1.1 Add a shared JSON stream writer for schema 3: meta, projects, secrets, identities, audit and app_refs from a bbolt read transaction. Touches: internal/store/backupdoc/stream.go, internal/store/backupdoc/stream_test.go, internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go
      Proof: test internal/store/backupdoc/stream_test.go TestWriteMatchesDocumentSchema
- [x] T1.2 Add `StreamDocument(ctx, io.Writer)` to the bbolt store and Raft FSM, returning `backup.Meta`; keep `ExportDocument` compatible. Touches: internal/store/bbolt/stream.go, internal/store/bbolt/export.go, internal/store/raft/document.go, internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go, internal/store/bbolt/export_test.go
      Proof: test internal/store/raft/document_test.go TestStreamDocument

## Phase 2: Raft Snapshot

Goal: hold one consistent read transaction and stream it during `Persist`.

- [x] T2.1 Rework `FSM.Snapshot` to open a read transaction, `Persist` to stream it, and `Release` to roll it back; prove round-trip and consistent audit state. Touches: internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go, internal/store/raft/identity_test.go
      Proof: test internal/store/raft/snapshot_test.go TestSnapshotRoundTrip

## Phase 3: Backup and Restore

Goal: use streaming for backups and bound restore memory.

- [x] T3.1 Add `WriteStream`, `StreamingSnapshotSource`, and a backup-service branch; wire raft/bbolt adapters in `main` and prove the source's `Snapshot` is not called. Touches: internal/backup/archive.go, internal/backup/archive_test.go, internal/backup/service.go, internal/backup/service_test.go, cmd/ans-backend/main.go
      Proof: test internal/backup/service_test.go TestServiceStreamingSource
- [x] T3.2 Add a decompressed restore limit (default 1 GiB, configurable) to `ReadDocument`/`Verify`/restore options; reject oversize before import. Touches: internal/backup/verify.go, internal/backup/verify_test.go, internal/restore/restore.go, internal/restore/restore_test.go, cmd/ans-backend/main.go
      Proof: test internal/backup/verify_test.go TestReadDocumentLimit

## Phase 4: Validation and Closeout

Goal: leave a gated, documented package.

- [x] T4.1 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `staticcheck ./...`, `govulncheck ./...`, `helm lint`, and focused tests; record proofs. Touches: internal/store/backupdoc/stream_test.go, internal/store/raft/snapshot_test.go, internal/backup/service_test.go, internal/backup/verify_test.go, internal/restore/restore_test.go
      Proof: command exit=0 go test -race ./...
- [x] T4.2 Update module contexts, docs and changelog fragments for streaming and restore limits. — Touches: docs/runbook.md, REPOSITORY_MAP.md, internal/store/raft/module-context/context.md, internal/store/backupdoc/module-context/context.md, cmd/module-context/context.md, internal/module-context/context.md, internal/store/raft/module-context/changelog/, internal/store/backupdoc/module-context/changelog/, cmd/module-context/changelog/, internal/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T4.1
- AC-002 -> T2.1, T4.1
- AC-003 -> T3.1, T4.1
- AC-004 -> T3.2, T4.1
- AC-005 -> T4.1, T4.2

## Notes

- `internal/store/backupdoc` is a new shared module for the writer; both bbolt and Raft feed it a read transaction.
- The S3 upload reads the completed temp file after the bbolt read transaction closes, so a slow network does not hold the transaction.
- Restore remains offline and still decodes the whole document up to the configured limit.

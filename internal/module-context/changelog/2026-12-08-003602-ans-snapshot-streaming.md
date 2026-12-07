### 2026-12-08 — Streaming backup and bounded restore

- The backup service uses `StreamingSnapshotSource` when available and writes
  the archive through `WriteStream`; the full-document path remains as a
  fallback.
- Restore enforces `--max-bytes` (default 1 GiB) on the decompressed document
  before importing.
- Card: ans-snapshot-streaming

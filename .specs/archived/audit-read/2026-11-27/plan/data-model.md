# Replicated Audit Log Data Model

## Record

```json
{
  "id": 42,
  "ts": "2026-11-27T10:00:00.123456789Z",
  "request_id": "req-...",
  "op": "reveal",
  "caller": "alice",
  "caller_id": "32-hex",
  "project": "payments",
  "secret": "database",
  "field": "password",
  "decision": "allow",
  "revision": 7,
  "duration_ms": 3
}
```

- `id` is a monotonically increasing sequence assigned by the FSM, not by the API.
- `ts` is supplied by the emitting node before the Raft append; the FSM never reads a clock.
- The event schema is the existing value-free `audit.Event`; `id` is added by the record envelope.
- No values, tokens, keys or plaintext fields are allowed.

## Storage

- New bbolt bucket `audit`: key = 8-byte big-endian `id`, value = JSON `Record`.
- New bucket `audit_meta`: `next_id` counter (and any prune checkpoint).
- The append command carries a batch/list of events; the FSM assigns consecutive IDs in one transaction and writes all records atomically.
- The prune command carries a cutoff (`before_id` and/or `before_ts`); the FSM deletes oldest records in bounded batches.
- Count retention is enforced on append; age retention is enforced by a leader prune command.

## Ordering and Cursor

- Newest-first reads use a reverse cursor over the `audit` bucket.
- The API cursor is an opaque encoding of the last returned `id`; clients must not interpret it.
- If the cursor record was evicted, return the next retained page or `400 invalid_cursor`; never silently skip into an unrelated range.

## Backup and Restore

- `backup.Document` gains an additive `audit` array of records.
- Old backups/snapshots without `audit` restore with an empty audit bucket, not an error.
- Restore replaces the audit bucket and resets `next_id` to the highest restored ID + 1.
- The store schema stays `3`; no migration or backfill.
- Only retained records are exported, so backup size follows the configured retention.

## Compatibility

- Existing stdout NDJSON audit is unchanged; the replicated record adds an `id` only in the API/FSM view.
- Old clients ignore `/v1/audit`.
- No secret values or token material enter the record, snapshot or backup.

## Retention

- Defaults: `audit.max_events = 10000`, `audit.max_age = 2160h` (90 days).
- Count eviction is oldest-first and runs in the append transaction or immediately after it, bounded.
- Age eviction runs on the leader at a configurable interval and is a no-op without a leader.
- The active limits are returned by the audit API status/metadata so admins can see what is retained.

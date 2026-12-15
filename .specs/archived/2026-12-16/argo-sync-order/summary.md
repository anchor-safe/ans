---
report_type: archive_summary
slug: argo-sync-order
status: completed
docs_language: en
archived_at: 2026-12-16T02:52:01+03:00
goal: "Hard-refresh first (to force a fresh render and refresh Argo CD's revision-keyed manifest cache for ans values stored outside Git), sync and wait for completion, then hard-refresh again; handle `another operation is already in progress` with wait/retry; prepare release 0.7.6."
---

# Archive Summary: argo-sync-order

- archived_at: 2026-12-16
- status: completed
- goal: Hard-refresh first (to force a fresh render and refresh Argo CD's revision-keyed manifest cache for ans values stored outside Git), sync and wait for completion, then hard-refresh again; handle `another operation is already in progress` with wait/retry; prepare release 0.7.6.

## What shipped

- AC-001 Given a real secret change with sync enabled, When the coordinator runs, Then it hard-refreshes first, syncs and waits for the terminal operation phase (bounded by `syncTimeout`), then hard-refreshes again, auditing `argo_refresh` and `argo_sync`; startup reconciliation still only refreshes and pre-sync refresh failure skips sync.
- AC-002 Given Argo CD sync returns HTTP 409 or HTTP 400 with message `another operation is already in progress`, When the client handles it, Then it waits for the running operation and retries sync once before the final refresh; Failed/Error phases return a sync error; other sync errors remain audited as errors.
- AC-003 Given the fix and version updates, When local checks run, Then they pass and chart/image/plugin/docs/test/production references point to 0.7.6 with production edits left uncommitted.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/argo-sync-order/do.md
- changes.json


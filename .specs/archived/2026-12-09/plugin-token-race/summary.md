---
report_type: archive_summary
slug: plugin-token-race
status: completed
docs_language: en
archived_at: 2026-12-09T13:17:30+03:00
goal: "Stop the plugin-token bootstrap Job from rotating a working token when the"
---

# Archive Summary: plugin-token-race

- archived_at: 2026-12-09
- status: completed
- goal: Stop the plugin-token bootstrap Job from rotating a working token when the

## What shipped

- AC-001 Given the existing plugin token validates with 200, When the Job runs, Then it keeps the token and only refreshes the identity fields.
- AC-002 Given the backend returns 401, When the Job runs, Then it rotates the token; given a transient 5xx, connection error or timeout, When retries are exhausted, Then it fails without rewriting the Secret.
- AC-003 Given the release metadata, When the version gate and chart checks run, Then chart, app, plugin and image tags are 0.5.2 and the docs/notes agree.

## Status

- tasks: 6/6 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/plugin-token-race/do.md
- changes.json


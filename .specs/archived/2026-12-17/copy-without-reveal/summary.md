---
report_type: archive_summary
slug: copy-without-reveal
status: completed
docs_language: en
archived_at: 2026-12-17T15:13:54+03:00
goal: "Let a permitted user copy one masked field or the whole secret as JSON to the clipboard without revealing values on screen, while keeping the existing backend authorization and audit events."
---

# Archive Summary: copy-without-reveal

- archived_at: 2026-12-17
- status: completed
- goal: Let a permitted user copy one masked field or the whole secret as JSON to the clipboard without revealing values on screen, while keeping the existing backend authorization and audit events.

## What shipped

- AC-001 Given a masked secret, When the user copies a field, Then the UI fetches only that field, writes the value to the clipboard, keeps it masked and shows no secret value in the DOM or messages.
- AC-002 Given a masked secret, When the user chooses Copy JSON, Then the UI fetches the secret, writes a pretty-printed fields JSON object to the clipboard, keeps values masked and does not reveal them.
- AC-003 Given a missing/forbidden field, network error or clipboard failure, When the user tries to copy, Then the UI shows a value-free error and does not leave a previously copied secret in the clipboard as a new success.
- AC-004 Given a pending copy request, When the selected secret changes or another copy starts, Then the stale response is ignored and does not write to the clipboard.

## Status

- tasks: 4/4 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/copy-without-reveal/do.md
- changes.json


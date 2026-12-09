---
report_type: archive_summary
slug: token-visibility
status: completed
docs_language: en
archived_at: 2026-12-09T15:02:32+03:00
goal: "Show a newly created or rotated identity token in a non-dismissible dialog, and"
---

# Archive Summary: token-visibility

- archived_at: 2026-12-09
- status: completed
- goal: Show a newly created or rotated identity token in a non-dismissible dialog, and

## What shipped

- AC-001 Given a create or rotate response with a token, When the UI receives it, Then a modal shows the token with Copy and "I stored it"; backdrop, Escape and the header X cannot dismiss it.
- AC-002 Given an existing identity, When the user needs a token, Then the key action is labelled as issuing a new token, shows the replacement after confirmation, and the page explains that old tokens are never shown again.
- AC-003 Given a binding row, When the user types in the project or secret field, Then existing names are suggested and filterable, secrets follow the selected project, and free text still works.
- AC-004 Given 0.5.4 metadata, When the UI tests/build, version gate and chart checks run, Then they pass.

## Status

- tasks: 11/11 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/token-visibility/do.md
- changes.json


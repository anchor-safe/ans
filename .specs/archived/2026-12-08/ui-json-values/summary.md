---
report_type: archive_summary
slug: ui-json-values
status: completed
docs_language: en
archived_at: 2026-12-08T18:08:53+03:00
goal: "Fields can be entered as nested JSON in the JSON tab, and stored JSON objects or"
---

# Archive Summary: ui-json-values

- archived_at: 2026-12-08
- status: completed
- goal: Fields can be entered as nested JSON in the JSON tab, and stored JSON objects or

## What shipped

- AC-001 Given the JSON tab, When a value is an object, array, number, boolean or null, Then it is accepted and stored as its JSON text (`{"value":1}`, `2`, `true`, `null`).
- AC-002 Given a stored object/array value, When the secret is revealed or the Fields editor is open, Then the value renders as a collapsible tree with a raw-string toggle; Copy still copies the raw value.
- AC-003 Given the editor, When the user switches JSON → Fields → JSON, Then objects/arrays stay structured and plain strings stay strings.
- AC-004 Given existing behavior, When the feature lands, Then string-only fields, invalid field names, empty values, create/update and the API remain unchanged.
- AC-005 Given the UI suite, When the card is complete, Then tests and the production build pass.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ui-json-values/do.md
- changes.json


# JSON field values and hierarchy view

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md
Baseline: worktree:78a01be0bf5ba5fd

## Goal

Fields can be entered as nested JSON in the JSON tab, and stored JSON objects or
arrays are readable as a collapsible hierarchy in the normal Fields/reveal view
without opening the JSON tab or raw string.
Out: no API, schema or resolver change; values remain strings on the server.

## Acceptance Criteria

- AC-001 Given the JSON tab, When a value is an object, array, number, boolean or null, Then it is accepted and stored as its JSON text (`{"value":1}`, `2`, `true`, `null`).
- AC-002 Given a stored object/array value, When the secret is revealed or the Fields editor is open, Then the value renders as a collapsible tree with a raw-string toggle; Copy still copies the raw value.
- AC-003 Given the editor, When the user switches JSON → Fields → JSON, Then objects/arrays stay structured and plain strings stay strings.
- AC-004 Given existing behavior, When the feature lands, Then string-only fields, invalid field names, empty values, create/update and the API remain unchanged.
- AC-005 Given the UI suite, When the card is complete, Then tests and the production build pass.

## Scope

- In: `ui/src/json.ts`, `ui/src/json.test.ts`, `ui/src/components/JsonValueView.tsx`, `ui/src/components/JsonValueView.test.ts`, `ui/src/components/SecretDetail.tsx`, `ui/src/components/SecretFieldsEditor.tsx`, `ui/src/components/JsonEditor.tsx`, `docs/ui.md`, `ui/module-context/context.md`, `ui/module-context/changelog/2026-12-08-180500-ui-json-values.md`
- Out: backend/storage types, resolver behavior, schema migration, JSON editing inside the value row.

## Tasks

- [x] T1.1 Extend the JSON helpers: parse any JSON value into field strings, emit objects/arrays as structured JSON, and cover round-trips. Touches: ui/src/json.ts, ui/src/json.test.ts
      Proof: test ui/src/json.test.ts serializes nested JSON values to field strings
- [x] T1.2 Add a read-only `JsonValueView` tree with expand/collapse and raw toggle. Touches: ui/src/components/JsonValueView.tsx, ui/src/components/JsonValueView.test.ts
      Proof: test ui/src/components/JsonValueView.test.ts renders a structured object as a tree
- [x] T1.3 Use the tree in the reveal view and Fields editor when a value is an object/array; update the JSON help text and keep Copy on the raw value. Touches: ui/src/components/SecretDetail.tsx, ui/src/components/SecretFieldsEditor.tsx, ui/src/components/JsonEditor.tsx
      Proof: code ui/src/components/SecretDetail.tsx
- [x] T1.4 Document nested JSON input, the hierarchy view and the raw toggle. — Touches: docs/ui.md, ui/module-context/context.md, ui/module-context/changelog/2026-12-08-180500-ui-json-values.md
      Proof: docs docs/ui.md
- [x] T1.5 Run UI tests/build and the Go suite; check a nested value round-trip and the raw toggle. Touches: ui/src/json.test.ts, ui/src/components/JsonValueView.test.ts, ui/src/components/SecretDetail.tsx, ui/src/components/SecretFieldsEditor.tsx
      Proof: command exit=0 npm test -- --run

## Acceptance Coverage

- AC-001 -> T1.1
- AC-002 -> T1.2, T1.3
- AC-003 -> T1.1, T1.3
- AC-004 -> T1.1, T1.3, T1.5
- AC-005 -> T1.5

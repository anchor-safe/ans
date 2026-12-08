# Relax field-name rules Tasks

## Phase Contract

Inputs: `spec.md`, constitution, API/resolve/UI module contexts.
Outputs: mixed-case field names accepted by model, resolver, API and UI, with tests and docs.
Stop if: project/secret names would also need to change, or the reference grammar needs a schema change.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/model/model.go`, `internal/model/model_test.go` | T1.1 |
| `internal/resolve/parse.go`, `internal/resolve/parse_test.go` | T1.2 |
| `ui/src/json.ts`, `ui/src/json.test.ts`, `ui/src/components/SecretFieldsEditor.tsx` | T2.1 |
| `internal/api/secret_create_test.go`, `internal/api/api_test.go` | T2.2 |
| `docs/ui.md`, `internal/api/module-context/context.md`, `internal/resolve/module-context/context.md`, `ui/module-context/context.md`, changelog | T3.1 |
| tests/build | T3.2 |

## Implementation Context

- MVP Goal: `appType` works in API, resolver and UI; project/secret names stay lowercase.
- Acceptance Boundaries: AC-001 — AC-004.
- Key Rules:
  - Field pattern: `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`.
  - Secret/project patterns stay `^[a-z0-9][a-z0-9._-]{0,127}$` / `^[a-z0-9][a-z0-9.-]{0,62}$`.
  - This is a relaxation: no stored field becomes invalid and no schema changes.
- Data/Domain Invariants:
  - Field names remain URL-safe; no spaces, `#`, `/` or leading separators.
  - Placeholder parsing keeps `project/secret` lowercase and only relaxes the segment after `#`.
- Contracts/Protocols:
  - API accepts mixed-case field names in create/update/field routes.
  - Resolver accepts `ans:prod/settings#appType`; rejects uppercase project/secret.
  - UI accepts mixed case and shows the updated rule.
- Decisions:
  - DEC-1: keep one field pattern in model and one byte class in the resolver; do not alias the secret pattern.
- Proof Signals: model/resolver/API/UI tests, `go test ./...`, `npm test`, `npm run build`.
- Out of Scope: uppercase project/secret names, new field characters, migrations.

## Phase 1: Validation Core

Goal: make the model and resolver accept mixed-case fields without loosening project/secret names.

- [x] T1.1 Split the field and secret patterns; allow mixed case in `ValidField` and update the model test table. Touches: internal/model/model.go, internal/model/model_test.go
      Proof: test internal/model/model_test.go TestValidNamesAndIDs
- [x] T1.2 Relax the resolver field pattern and byte class while keeping project/secret lowercase; add accept/reject cases. Touches: internal/resolve/parse.go, internal/resolve/parse_test.go
      Proof: test internal/resolve/parse_test.go TestScanAcceptsMixedCaseField

## Phase 2: API and UI

Goal: prove the relaxed rule end to end and align the editor.

- [x] T2.1 Allow mixed case in the UI field-name validator, update the message/hint, and flip the JSON tests. Touches: ui/src/json.ts, ui/src/json.test.ts, ui/src/components/SecretFieldsEditor.tsx
      Proof: test ui/src/json.test.ts accepts mixed-case field names
- [x] T2.2 Add an API test that creates, updates and reveals a mixed-case field (and still rejects an invalid separator/space). Touches: internal/api/secret_create_test.go, internal/api/api_test.go
      Proof: test internal/api/secret_create_test.go TestMixedCaseFieldLifecycle

## Phase 3: Documentation and Validation

Goal: document the narrow relaxation and leave the package reviewable.

- [x] T3.1 Document mixed-case fields, the unchanged project/secret rule and the reference behaviour. — Touches: docs/ui.md, internal/api/module-context/context.md, internal/resolve/module-context/context.md, ui/module-context/context.md, internal/module-context/changelog/2026-12-08-175350-relax-field-names.md, internal/resolve/module-context/changelog/2026-12-08-175350-relax-field-names.md, internal/api/module-context/changelog/2026-12-08-175350-relax-field-names.md, ui/module-context/changelog/2026-12-08-175350-relax-field-names.md, .speckeep/changelog/2026-12-08-175350-relax-field-names.md
      Proof: docs docs/ui.md
- [x] T3.2 Run the full Go/UI suites, typecheck/build and a focused resolver/API check. — Touches: internal/model/model_test.go, internal/resolve/parse_test.go, internal/api/secret_create_test.go, internal/api/api_test.go, ui/src/json.test.ts
      Proof: command exit=0 go test -count=1 ./...

## Acceptance Coverage

- AC-001 -> T1.1, T2.2, T3.2
- AC-002 -> T1.2, T3.2
- AC-003 -> T2.1, T3.2
- AC-004 -> T3.2

## Notes

- Do not change `ValidProject` or `ValidSecret`; only `ValidField`.
- Keep the UI secret-name hint lowercase; only the field hint changes.

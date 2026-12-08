# Create a secret with fields Tasks

## Phase Contract

Inputs: `spec.md`, constitution, `internal/api/module-context/context.md`, `ui/module-context/context.md`.
Outputs: atomic create-with-fields API, UI create dialog with the shared field editor, tests and docs.
Stop if: the create path needs a schema change or the UI would still require a follow-up PUT.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/api/secrets.go` | T1.1 |
| `internal/api/api_test.go` | T1.2 |
| `ui/src/api.ts`, `ui/src/api.test.ts` | T2.2, T2.3 |
| `ui/src/components/SecretFieldsEditor.tsx` | T2.1 |
| `ui/src/components/SecretForm.tsx` | T2.1 |
| `ui/src/json.ts`, `ui/src/json.test.ts` | T2.4 |
| `ui/src/pages/Project.tsx` | T2.2 |
| `docs/ui.md`, `internal/api/module-context/context.md`, `ui/module-context/context.md`, changelog | T3.2 |
| tests/build | T3.3 |

## Implementation Context

- MVP Goal: one POST creates a secret with data at revision 1.
- Acceptance Boundaries: AC-001 — AC-006.
- Key Rules:
  - Reuse the existing `model.ValidField` and value checks; reject the whole request before any write.
  - Never put values in the audit event; the event lists field names only.
  - Keep `{ "name": ... }` valid and byte-compatible for existing clients.
- Data/Domain Invariants:
  - A created secret has revision 1 whether or not fields are supplied.
  - The project revision increments once per successful create.
  - Invalid input leaves the project revision and secret list untouched.
- Contracts/Protocols:
  - Request: `{ "name": string, "fields"?: { [name]: string } }`.
  - Response: unchanged `{project, secret, revision, project_revision}`.
  - Audit: `secret_create` with `secret`, `fields`, `revision`, `decision=allow`.
- Decisions:
  - DEC-1: extract the Fields/JSON editor from `SecretForm` into `SecretFieldsEditor` so create and edit share validation and presentation.
  - DEC-2: keep the create dialog's field editor optional; an empty map still creates an empty secret.
- Proof Signals: API tests for fields/no fields/invalid/audit, API client test for the request body, `npm test`, `npm run build`, `go test ./...`.
- Out of Scope: per-field ACL, templates, bulk import, update/delete changes.

## Phase 1: API

Goal: make the create endpoint store fields and the correct revision in one write.

- [x] T1.1 Extend `createSecretRequest` with optional `fields`, validate names/values, populate the new document before `putProject`, include field names in the `secret_create` audit event, and keep the response shape. Touches: internal/api/secrets.go
      Proof: code internal/api/secrets.go
- [x] T1.2 Prove create with fields, create without fields, invalid name/value and the audit/revision behaviour; assert no mutation on rejection. — Touches: internal/api/secret_create_test.go
      Proof: test internal/api/secret_create_test.go TestCreateSecretWithFields

## Phase 2: UI

Goal: let the New secret dialog collect fields and send one request.

- [x] T2.1 Extract the Fields/JSON editor from `SecretForm` into a reusable `SecretFieldsEditor` with identical validation and display; keep `SecretForm` behaviour unchanged. Touches: ui/src/components/SecretFieldsEditor.tsx, ui/src/components/SecretForm.tsx
      Proof: code ui/src/components/SecretFieldsEditor.tsx
- [x] T2.2 Extend `api.createSecret` to accept fields and replace the name-only dialog with name + `SecretFieldsEditor`; send one POST, navigate to the populated detail and never call PUT after create. Touches: ui/src/api.ts, ui/src/pages/Project.tsx
      Proof: code ui/src/pages/Project.tsx
- [x] T2.3 Add a client test asserting the create request body includes fields and omits them when empty; check a dialog-level error path manually. Touches: ui/src/api.test.ts
      Proof: test ui/src/api.test.ts secret create
- [x] T2.4 Validate field names in the shared editor with the API pattern, show the rule inline, and cover uppercase/leading-separator cases. Touches: ui/src/json.ts, ui/src/json.test.ts, ui/src/components/SecretFieldsEditor.tsx
      Proof: test ui/src/json.test.ts rejects field names the API cannot store

## Phase 3: Validation and Documentation

Goal: prove the flow and record the contract.

- [x] T3.1 Run focused API/UI tests, the full Go suite and the UI typecheck/build; record the revision and audit evidence. — Touches: internal/api/secret_create_test.go, ui/src/api.test.ts, ui/src/json.test.ts
      Proof: command exit=0 go test -count=1 ./...
- [x] T3.2 Document the create-with-fields contract and the UI flow. — Touches: docs/ui.md, internal/api/module-context/context.md, ui/module-context/context.md, ui/module-context/changelog/2026-12-08-173527-secret-create-fields.md, internal/api/module-context/changelog/2026-12-08-173527-secret-create-fields.md, .speckeep/changelog/2026-12-08-173527-secret-create-fields.md
      Proof: docs docs/ui.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T3.1
- AC-002 -> T1.1, T1.2
- AC-003 -> T1.1, T1.2
- AC-004 -> T2.1, T2.2, T2.3
- AC-005 -> T2.4, T3.1
- AC-006 -> T3.1

## Notes

- If extracting the editor grows beyond a mechanical move, stop and split the refactor into its own task instead of duplicating the editor.
- The audit event must not include values; assert this in the API test.

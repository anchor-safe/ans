# Relax field-name rules

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/resolve/module-context/context.md, ui/module-context/context.md

## Scope Snapshot

- In scope: allow mixed-case field names such as `appType` and `apiKey` in the API, resolver grammar and UI.
- Out of scope: uppercase project or secret names, spaces, new schema or URL changes.

## Goal

A person can store and resolve fields written in camelCase instead of renaming them to `app_type`. Project and secret names stay lowercase because they are path and reference identifiers; only the field segment becomes case-insensitive.

## Primary User Flow

1. A person edits a secret and adds `appType` with a value.
2. The UI accepts the name; one save succeeds and a reveal returns the field.
3. A manifest can use `<ans:prod/settings#appType>` and the plugin resolves it.
4. Lowercase fields and all existing references keep working.

## User Stories

none

## MVP Slice

Model + resolver + UI accept mixed-case field names; one API and one resolver test prove it. AC-001, AC-002, AC-003.

## First Deployable Outcome

`appType` can be created, updated, revealed and referenced without a migration.

## Scope

- Field-name validation in `internal/model` and `internal/resolve`.
- API integration coverage for mixed-case fields.
- UI field-name validation and hint.
- Documentation.

## Context

- `ValidField` currently shares the lowercase `namePattern` with `ValidSecret`; the resolver uses the same pattern and byte class for fields.
- Project/secret names are used in paths and reference grammar and must stay lowercase.
- This is a relaxation: every currently valid name stays valid and no stored data changes.
- The UI already validates against the backend rule and shows an inline error.

## Dependencies

none

## Requirements

- RQ-001 `model.ValidField` accepts `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`; `ValidProject` and `ValidSecret` keep their lowercase patterns.
- RQ-002 The resolver parser accepts mixed-case fields in `ans:<project>/<secret>#<field>` and annotation-scoped tokens; uppercase project or secret remains invalid.
- RQ-003 Field create/update/get/delete and placeholder resolution work for `appType`; lowercase fields are unchanged and no schema migration is needed.
- RQ-004 The UI accepts mixed-case field names, keeps the inline rule hint accurate, and still rejects spaces and leading separators; secret/project names keep their lowercase hint.
- RQ-005 Tests and docs cover the new rule and the unchanged project/secret rule.

## Acceptance Criteria

### AC-001 API mixed-case field

- **Given** a project
- **When** a secret is created or updated with `appType` and revealed
- **Then** the field is stored and returned with its value.
- Evidence: API test.

### AC-002 Resolver mixed-case field

- **Given** `ans:prod/settings#appType`
- **When** the reference is parsed and resolved
- **Then** it is accepted; `ans:Prod/settings#appType` and `ans:prod/Settings#appType` remain invalid.
- Evidence: resolver test.

### AC-003 UI field name

- **Given** the Fields/JSON editor
- **When** the user types `appType`
- **Then** no validation error is shown; a name with a space or leading separator is still rejected inline.
- Evidence: JSON helper test plus manual check.

### AC-004 Regression

- **Given** the full suite
- **When** the change is complete
- **Then** Go/UI tests, typecheck/build and existing references pass.
- Evidence: `go test ./...`, `npm test`, `npm run build`.

## Assumptions

- Only the field segment is relaxed; project and secret names remain lowercase.
- Field names stay URL-safe: letters, digits, dots, dashes and underscores, starting with a letter or digit.
- No data migration is required because this only accepts more names.

## Open Questions

none

# Create a secret with fields

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, ui/module-context/context.md

## Scope Snapshot

- In scope: create a secret and its fields atomically in one API call, so the first revision already contains the data.
- Out of scope: per-field roles, secret templates, bulk import, changing the update/delete flow.

## Goal

A person can enter a secret name and its fields in one dialog and get a secret at revision 1 with that data. Today the create call accepts only a name, so the UI must follow with a `PUT` and the secret jumps to revision 2 before anyone edits it.

## Primary User Flow

1. The user opens **New secret**, enters a name and one or more fields (Fields or JSON).
2. The UI sends one `POST /v1/projects/{p}/secrets` with `name` and `fields`.
3. The backend validates and stores the document at revision 1; the project revision increments once.
4. The detail panel opens with the fields already present; no follow-up save occurs.
5. An empty fields map still creates an empty secret, preserving the current behaviour.

## User Stories

none

## MVP Slice

API accepts `fields` on create and the UI sends one request. AC-001, AC-003, AC-004.

## First Deployable Outcome

A reviewer creates a secret with fields and sees `revision 1`, the field values on GET, and a single `secret_create` audit event with the field names.

## Scope

- `POST /v1/projects/{project}/secrets` request/response and handler.
- Field validation and audit for the create path.
- UI create dialog, API client and shared field editor.
- Tests and documentation.

## Context

- `createSecretRequest` currently has only `Name`; `model.NewSecretDocument` starts with no fields, so the UI must `PUT` afterwards and the revision becomes 2.
- `PUT` already validates field names with `model.ValidField`, rejects empty values, and writes all fields in one revision. The create path can reuse those rules.
- The UI create dialog has only a name; the full Fields/JSON editor lives inside `SecretForm` for editing.
- The audit event for creation is `secret_create`; it should carry the field names but never values.
- Existing clients that send only `{ "name": ... }` must keep working unchanged.

## Dependencies

none

## Requirements

- RQ-001 `POST /v1/projects/{project}/secrets` accepts an optional `fields` object of string values; omitted or empty creates an empty secret as today.
- RQ-002 Validate every field name and value before any write; an invalid request returns `400` and creates no secret, no project revision and no allow audit.
- RQ-003 The created document contains the supplied fields at revision 1, with the field timestamps set; the project revision increments once; the response revision is 1.
- RQ-004 The `secret_create` audit event reports the field names (never values) and the revision.
- RQ-005 The UI creation dialog collects a name and fields using the same Fields/JSON editor as editing, sends one request, and opens the populated secret at revision 1 without a second save.
- RQ-006 The shared editor rejects field names outside the API's lowercase pattern before sending, names the offending field and disables save.
- RQ-007 The empty-secret flow, existing API clients, update/delete, search/pagination and themes remain unchanged.

## Acceptance Criteria

### AC-001 Create with fields

- **Given** an editor token
- **When** it POSTs a secret with name and two valid fields
- **Then** the response is `201` with revision 1; GET returns both values; the project revision increments once; one `secret_create` audit event lists both field names.
- Evidence: API test.

### AC-002 Create without fields

- **Given** the same endpoint
- **When** the body has only `name`
- **Then** the secret is created empty at revision 1, exactly as before.
- Evidence: API test.

### AC-003 Invalid fields

- **Given** a create body with an invalid field name or an empty value
- **When** it is submitted
- **Then** it returns `400`, the secret list is unchanged and no project revision or allow audit is written.
- Evidence: API test.

### AC-004 UI single request

- **Given** the New secret dialog with a name and fields
- **When** the user creates it
- **Then** the UI sends one POST with fields and navigates to a detail showing revision 1; no PUT follows.
- Evidence: API client test plus manual check.

### AC-005 UI field name validation

- **Given** the shared Fields/JSON editor
- **When** a field name contains uppercase letters or starts with a separator
- **Then** it shows a message naming the field and the Create/Save button stays disabled; no request is sent.
- Evidence: JSON helper test plus manual check.

### AC-006 Regression

- **Given** the full suite
- **When** the package is complete
- **Then** Go/UI tests, typecheck/build and existing secret flows still pass.
- Evidence: `go test ./...`, `npm test`, `npm run build`.

## Assumptions

- Fields are a JSON object of string values; there is no per-field metadata in this version.
- The create dialog can reuse the existing Fields/JSON editor by extracting it from `SecretForm`.
- An empty fields object remains a valid way to create a secret before adding data.

## Open Questions

none

# Anchor Safe: Secret Scopes API Contract

## Scope

- Related acceptance IDs: `AC-004`..`AC-011`, `AC-016`, `AC-018`
- Related decision IDs: `DEC-003`, `DEC-004`, `DEC-005`, `DEC-007`, `DEC-009`

## Conventions

- Base path `/v1`; JSON bodies; the existing `{"error":{"code","message","details"}}` envelope.
- Authorization is deny-by-default: root/admin bypass, otherwise the effective role from `DM-004`.
- `project` and `secret` are path parameters; `field` is a path parameter for field routes.
- No `/v1/projects/{project}/fields/{field}` routes exist after this feature; they return 404.
- `schema_unsupported` is a new code; the remaining codes are unchanged.

## API-001 Create project

- Purpose: allocate a project before secrets or grants exist.
- Trigger: `POST /v1/projects`
- Inputs: `name` - string, required, project regex, unique.
- Outputs: `{name, revision:1}` with 201.
- Errors: 400 invalid name, 401 unauthenticated, 403 not admin, 409 duplicate.
- Idempotency: not idempotent; a retry after success is 409.
- Notes: admin/root only; audit `project_create`.
- Related acceptance IDs: `AC-004`.

## API-002 List projects

- Purpose: show only the projects the caller can open.
- Trigger: `GET /v1/projects`
- Inputs: none.
- Outputs: `{"projects":[{"name","revision","secret_count"}]}`; `secret_count` counts visible secrets.
- Errors: 401, 503 `not_ready`.
- Notes: admin sees all; otherwise a project is included when the identity has a project binding or any `project/secret` binding.
- Related acceptance IDs: `AC-006`, `AC-010`.

## API-003 Get project

- Purpose: list secret metadata without revealing values.
- Trigger: `GET /v1/projects/{project}`
- Inputs: path `project`.
- Outputs: `{"project","revision","secrets":{"name":{"revision","updated_at","fields":["host","port"]}}}`; `fields` contains names only.
- Errors: 401, 403 no visible secret and no project binding, 404 missing project, 503.
- Notes: filters secrets by effective view; never emits a value; audit `list_secrets` with visible names, no values.
- Related acceptance IDs: `AC-006`, `AC-015`.

## API-004 Delete project

- Purpose: remove a project and every secret it owns.
- Trigger: `DELETE /v1/projects/{project}`
- Inputs: path `project`.
- Outputs: 204.
- Errors: 401, 403 not admin, 404 missing, 409 revision conflict if the store rejects, 503.
- Notes: admin/root only; audit `project_delete`; the store record is deleted (no tombstone).
- Related acceptance IDs: `AC-004`.

## API-005 Create secret

- Purpose: allocate a secret, including an empty one for pre-provisioned grants.
- Trigger: `POST /v1/projects/{project}/secrets`
- Inputs: `name` - string, required, secret regex.
- Outputs: `{name, revision:1}` with 201.
- Errors: 400 invalid name, 401, 403 (needs project editor or editor on that exact secret), 404 project, 409 duplicate.
- Notes: audit `secret_create`; the document revision advances.
- Related acceptance IDs: `AC-005`.

## API-006 Reveal secret

- Purpose: return every field of one secret; this is the only value-bearing read.
- Trigger: `GET /v1/projects/{project}/secrets/{secret}`
- Inputs: path `project`, `secret`.
- Outputs: `{"project","secret","revision","project_revision","fields":{"name":"value"}}`.
- Errors: 401, 403, 404 project or secret, 503.
- Notes: requires view on the secret; audit one `reveal_secret` with field names, never values.
- Related acceptance IDs: `AC-007`, `AC-010`.

## API-007 Replace secret

- Purpose: atomic save from the Fields or JSON editor.
- Trigger: `PUT /v1/projects/{project}/secrets/{secret}`
- Inputs:
  - `if_revision` - uint64, required when the secret exists; `0` when it must be created
  - `fields` - object, string keys to string values; may be empty
- Outputs: `{project_revision, secret_revision}`.
- Errors: 400 invalid name/field/value or non-string value, 401, 403, 404 project, 409 stale `if_revision`, 413 document too large, 503.
- Notes: creates the secret when missing; replaces all fields; advances document and secret revisions once; audit `write_secret` with field names.
- Related acceptance IDs: `AC-008`.

## API-008 Delete secret

- Purpose: remove a secret and all its fields.
- Trigger: `DELETE /v1/projects/{project}/secrets/{secret}`
- Inputs: path.
- Outputs: 204.
- Errors: 401, 403, 404, 503.
- Notes: project editor or secret editor; audit `secret_delete`.
- Related acceptance IDs: `AC-005`.

## API-009 Field operations

- Purpose: keep CLI/automation field-level access while the UI uses the secret route.
- Triggers:
  - `PUT /v1/projects/{project}/secrets/{secret}/fields/{field}` body `{value}`
  - `GET /v1/projects/{project}/secrets/{secret}/fields/{field}`
  - `DELETE /v1/projects/{project}/secrets/{secret}/fields/{field}`
- Outputs: PUT `{project_revision, secret_revision}`; GET `{project, secret, field, value, revision}`; DELETE 204.
- Errors: 400 invalid/empty, 401, 403, 404, 413, 503.
- Notes: PUT creates the secret when missing; GET audits `reveal` with the field; DELETE removes only the field.
- Related acceptance IDs: `AC-009`.

## API-010 Resolve

- Purpose: batch substitution for the filter and CLI.
- Trigger: `POST /v1/resolve`
- Inputs: `refs` - array of `{project, secret, field}`; all three required.
- Outputs: `{"values":{"project/secret#field":"value"},"revisions":{"project/secret":N}}`.
- Errors: 400 invalid/empty/too many refs, 403 with `details.forbidden` (all offending keys), 404 with `details.missing`, 503.
- Notes: all-or-nothing; the authorization check happens for every ref before any decryption is returned; audit `resolve` with refs and decision.
- Related acceptance IDs: `AC-011`.

## API-011 Identities and `/v1/me`

- Purpose: expose scopes to the UI and admins.
- Triggers: `GET /v1/me`, `GET/POST/PUT/DELETE /v1/identities`
- Inputs: `bindings` - object mapping a scope (`project` or `project/secret`) to `viewer|editor`.
- Outputs: the existing identity shape; `bindings` keys now include `/` for secret scopes.
- Errors: 400 invalid scope/role, 401, 403 not admin, 404, 409.
- Notes: only admins manage identities; token material is returned once on create; audit `identity_*`.
- Related acceptance IDs: `AC-010`, `AC-014`.

## Errors and Status

| Code | Status | Meaning |
|---|---|---|
| `invalid_argument` | 400 | malformed name, scope, field or JSON body |
| `unauthenticated` | 401 | missing, invalid or revoked token |
| `forbidden` | 403 | no role for the project/secret or not an admin |
| `not_found` | 404 | project, secret or field does not exist; old routes |
| `conflict` | 409 | duplicate name or stale `if_revision` |
| `payload_too_large` | 413 | value or document over the limit |
| `schema_unsupported` | 400/422 | schema-1 document; recreate the store |
| `not_ready` | 503 | no leader / election in progress |

# Anchor Safe: Encrypted Local Secret Core API Contract

## Scope

- Related acceptance IDs: `AC-001`..`AC-013`
- Related decision IDs: `DEC-003`, `DEC-005`, `DEC-006`, `DEC-010`
- Base path: `/v1`. All responses are JSON except `204`. All `/v1` responses send `Cache-Control: no-store` and `X-Request-ID`.

## Authentication

- Every `/v1` request requires `Authorization: Bearer <token>`.
- Missing or wrong token: `401` with `{"error":{"code":"unauthenticated"}}` and `WWW-Authenticate: Bearer`.
- Comparison is constant-time; the token never appears in responses, logs or audit events.
- `/healthz` and `/readyz` are unauthenticated and expose no configuration.

## Error Model

```json
{"error":{"code":"not_found","message":"field not found","details":{"missing":["a#b"]}}}
```

| Code | HTTP | Meaning |
|---|---|---|
| `invalid_argument` | 400 | Bad name, empty value, malformed body |
| `too_many_refs` | 400 | Resolve exceeded 256 references |
| `unauthenticated` | 401 | Missing or wrong token |
| `not_found` | 404 | Project or field absent |
| `payload_too_large` | 413 | Value over 64 KiB, document over 1 MiB, body over 1 MiB |
| `key_unavailable` | 503 | Key not loaded or store not ready |
| `key_mismatch` | 500 | Record cannot be decrypted with the loaded keyset |
| `corrupt` | 500 | Record or document failed consistency checks |
| `internal` | 500 | Unexpected failure |

## API-001 Put Field

- Purpose: create or replace one field and persist the re-encrypted project document.
- Trigger: `PUT /v1/projects/{project}/fields/{field}`
- Inputs:
  - `project` - path, required, `^[a-z0-9][a-z0-9.-]{0,62}$`
  - `field` - path, required, `^[a-z0-9][a-z0-9._-]{0,127}$`
  - `value` - body string, required, non-empty, `<= 64 KiB`
- Outputs:
  - `project`, `field` - echoed identifiers
  - `revision` - integer, the new project revision
- Errors: `invalid_argument`, `payload_too_large`, `unauthenticated`, `key_unavailable`
- Idempotency / Ordering: not idempotent by design; a repeated identical `PUT` still increments `revision`.
- Notes: body is `{"value":"..."}`; unknown JSON fields are rejected to catch typos.
- Related acceptance IDs: `AC-001`, `AC-004`, `AC-011`, `AC-012`

## API-002 Get Field

- Purpose: reveal one field value.
- Trigger: `GET /v1/projects/{project}/fields/{field}`
- Inputs: `project`, `field` - path, required.
- Outputs: `project`, `field`, `value` - string, `revision` - integer.
- Errors: `not_found`, `unauthenticated`, `key_unavailable`, `key_mismatch`
- Idempotency / Ordering: safe and repeatable.
- Notes: emits an audit `reveal` event. `ans get` writes `value` raw to stdout.
- Related acceptance IDs: `AC-001`, `AC-003`, `AC-012`

## API-003 Get Project

- Purpose: list a project with all field values; used by the future UI.
- Trigger: `GET /v1/projects/{project}`
- Inputs: `project` - path, required.
- Outputs: `project`, `revision` - integer, `fields` - object of field name to value; may be empty.
- Errors: `not_found`, `unauthenticated`, `key_unavailable`
- Idempotency / Ordering: safe and repeatable.
- Notes: emits an audit `reveal_project` event; no field ordering guarantee.
- Related acceptance IDs: `AC-004`, `AC-005`

## API-004 List Projects

- Purpose: discover projects without revealing values.
- Trigger: `GET /v1/projects`
- Inputs: none.
- Outputs: `projects` - array of `{name, revision}`, sorted by name.
- Errors: `unauthenticated`, `key_unavailable`
- Idempotency / Ordering: safe; ordering stable by name.
- Notes: never decrypts documents, so it works even when individual records are corrupt.
- Related acceptance IDs: `AC-005`

## API-005 Delete Field

- Purpose: remove a field and persist the re-encrypted document.
- Trigger: `DELETE /v1/projects/{project}/fields/{field}`
- Inputs: `project`, `field` - path, required.
- Outputs: `204 No Content`.
- Errors: `not_found`, `unauthenticated`, `key_unavailable`
- Idempotency / Ordering: deleting a missing field is `404`; a repeated delete is therefore not silently successful.
- Notes: the project record remains with an empty `fields` object when the last field is removed.
- Related acceptance IDs: `AC-005`

## API-006 Resolve Batch

- Purpose: return many values for one render in a single call; the future CMP uses only this endpoint.
- Trigger: `POST /v1/resolve`
- Inputs:
  - `refs` - array, required, 1..256 entries of `{project, field}`; duplicates allowed and resolved once.
- Outputs:
  - `revisions` - object of project name to revision used
  - `values` - object keyed `"<project>#<field>"`
- Errors: `not_found` with `details.missing` listing every unresolved reference and **no values**; `too_many_refs`; `invalid_argument`; `unauthenticated`; `key_unavailable`
- Idempotency / Ordering: safe and repeatable; all-or-nothing.
- Notes: a request containing one missing reference returns `404` and zero values, so a renderer can never deploy a partial set. Audit emits one `resolve` event with the project and field list.
- Related acceptance IDs: `AC-006`

## API-007 Health and Readiness

- Purpose: separate liveness from dependency readiness.
- Trigger: `GET /healthz`, `GET /readyz`
- Inputs: none.
- Outputs: `{"status":"ok"}` for liveness; `{"status":"ready"}` or `{"status":"not_ready","reason":"..."}` for readiness.
- Errors: `503` on `readyz` when the store is not open or the key is not loaded.
- Idempotency / Ordering: safe.
- Notes: no authentication, no secrets, no configuration echo; `reason` is a fixed enum such as `key_missing`, `store_locked`.
- Related acceptance IDs: `AC-003`, `AC-013`

## Notes

- CLI exit codes map to the error model: `0` success, `2` usage, `4` not found, `5` unauthenticated, `1` everything else.
- `X-Request-ID` is generated when absent and echoed; it is the join key between audit events and server logs.
- Response field order is not part of the contract.

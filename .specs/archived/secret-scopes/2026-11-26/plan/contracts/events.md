# Anchor Safe: Audit Event Contract

## Scope

- Related acceptance IDs: `AC-007`..`AC-011`, `AC-018`
- Related decision IDs: `DEC-004`

## Conventions

- Existing JSON-lines audit format; one event per accepted or denied operation.
- Common fields: `ts`, `request_id`, `op`, `caller`, `caller_id`, `decision`, `project`, `secret`, `field`/`fields`, `revision`, `duration_ms`.
- No event may contain a field value, a token, or a decrypted document.
- `fields` is a sorted list of field names; `secret` is a single name.

## EVT-001 Project events

- Producer: backend project handlers and FSM operations.
- Consumer: audit log; operators.
- Trigger: `POST /v1/projects`, `DELETE /v1/projects/{project}`.
- Payload: `op=project_create|project_delete`, `project`, `decision`, `revision` when available.
- Delivery: synchronous JSON line; failure to write does not change the response semantics.
- Related acceptance IDs: `AC-004`, `AC-018`.

## EVT-002 Secret events

- Producer: backend secret handlers.
- Consumer: audit log; operators.
- Trigger: secret create, reveal, replace, delete.
- Payload:
  - `secret_create` / `secret_delete`: `project`, `secret`, `decision`
  - `reveal_secret`: `project`, `secret`, `fields` (names only), `revision`, `decision`
  - `write_secret`: `project`, `secret`, `fields` (names only), `revision`, `ciphertext_sha256`, `decision`
- Ordering: one event per accepted write; a stale `if_revision` produces a deny event with the same fields.
- Related acceptance IDs: `AC-007`, `AC-008`, `AC-018`.

## EVT-003 Field and resolve events

- Producer: backend field handlers and `/v1/resolve`.
- Consumer: audit log; operators.
- Trigger: field put/get/delete, batch resolve.
- Payload:
  - `put` / `delete`: `project`, `secret`, `field`, `decision`, `revision`, `ciphertext_sha256` for writes
  - `reveal`: `project`, `secret`, `field`, `decision`, `revision`
  - `resolve`: `refs` (all `project/secret#field` keys), `decision`, `duration_ms`; a deny event also lists `forbidden`
- Notes: `resolve` never logs values or a partially resolved map.
- Related acceptance IDs: `AC-009`, `AC-011`, `AC-018`.

## EVT-004 Listing event

- Producer: project listing and detail handlers.
- Consumer: audit log.
- Trigger: `GET /v1/projects`, `GET /v1/projects/{project}`.
- Payload: `op=list_projects|list_secrets`, `project` for detail, `secrets`/`fields` names where useful, `decision`; no values.
- Related acceptance IDs: `AC-006`, `AC-015`.

## EVT-005 Identity events

- Producer: identity handlers.
- Consumer: audit log.
- Trigger: identity create/update/delete, token list/revoke.
- Payload: existing fields plus `bindings` scopes when useful; never token hashes or token material.
- Related acceptance IDs: `AC-010`, `AC-014`.

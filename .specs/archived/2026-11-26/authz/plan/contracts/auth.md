# Authorization Contract

## Scope

- Related acceptance IDs: `AC-001`..`AC-013`
- Related decision IDs: `DEC-001`..`DEC-009`

## Authentication

- Every `/v1` request sends `Authorization: Bearer <token>`.
- The configured root token authenticates as the `root` identity with the global admin role.
- Any other token is looked up by SHA-256 hash in the replicated registry; unknown or revoked tokens get `401 unauthenticated`.
- `/healthz` and `/readyz` stay unauthenticated.
- Tokens are trimmed of surrounding whitespace before hashing.

## Role Matrix

| Endpoint | viewer | editor | admin/root |
|---|---|---|---|
| `GET /v1/projects` | bound projects only | bound projects only | all |
| `GET /v1/projects/{p}` | bound | bound | all |
| `GET /v1/projects/{p}/fields/{f}` | bound | bound | all |
| `PUT /v1/projects/{p}/fields/{f}` | 403 | bound | all |
| `DELETE /v1/projects/{p}/fields/{f}` | 403 | bound | all |
| `POST /v1/resolve` | bound refs only | bound refs only | all |
| `GET /v1/cluster` | allowed | allowed | allowed |
| `GET /v1/me` | allowed | allowed | allowed |
| `/v1/identities*` | 403 | 403 | allowed |

Unbound projects return `403 forbidden` for direct access and are omitted from listings.

## API-001 `GET /v1/me`

- Outputs: `name`, `root` (bool), `admin` (bool), `bindings` (object project -> role). Empty object when none.
- Errors: `401`.
- Notes: no secret material, no token hash, `Cache-Control: no-store`.

## API-002 `GET /v1/identities`

- Auth: admin/root.
- Outputs: array of `{id, name, admin, bindings, created_at}`; never `token` or `token_hash`.
- Errors: `401`, `403`.

## API-003 `POST /v1/identities`

- Auth: admin/root.
- Inputs: `name` (required), `admin` (bool), `bindings` (project -> `viewer|editor`).
- Outputs: the metadata above plus `token` - the secret, present only in this response.
- Errors: `400 invalid_argument` for bad names/roles, `409 conflict` for a duplicate hash (practically impossible), `401`, `403`.
- Notes: the server generates the id and the token; the client must store it immediately.

## API-004 `PUT /v1/identities/{id}`

- Auth: admin/root.
- Inputs: `name`, `admin`, `bindings`; the token is not accepted and does not change.
- Outputs: updated metadata.
- Errors: `400`, `401`, `403`, `404`.

## API-005 `DELETE /v1/identities/{id}`

- Auth: admin/root.
- Outputs: `204`.
- Errors: `401`, `403`, `404`; attempts to delete the root identity return `400 invalid_argument` because it has no record.
- Notes: the identity making the request may revoke itself; the response completes, later requests get `401`.

## Error Codes

| Code | HTTP | Meaning |
|---|---|---|
| `unauthenticated` | 401 | missing, malformed, unknown or revoked token |
| `forbidden` | 403 | authenticated but lacks the role for this project/operation |
| `invalid_argument` | 400 | bad identity payload, bad role, bad project name |
| `not_found` | 404 | identity id does not exist |
| `not_ready` | 503 | authorization state unavailable (no quorum) |

Batch resolve with forbidden references returns `403` and `details.forbidden` listing `project#field` keys, with no values.

## Audit

- `caller` is the identity name; `caller_id` is the identity id (`root` for the root credential).
- Denied requests emit `decision: deny` with the same identity fields.
- Tokens and hashes never appear in audit events or logs.

## Compatibility

- Existing endpoints keep their request and response shapes.
- The root token keeps full access; no client change is required.
- Listing is narrower for scoped tokens by design; this is the only behavior change for non-root callers.

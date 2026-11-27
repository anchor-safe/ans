# Token Lifecycle API Contract

All routes are under `/v1`, require a bearer token, and are admin-only except authentication itself.

## Identity view

```json
{
  "id": "32-hex",
  "name": "argocd-plugin",
  "admin": false,
  "default_viewer": true,
  "bindings": {"payments": "viewer"},
  "created_at": "2026-11-27T00:00:00Z",
  "expires_at": "2027-02-25T00:00:00Z",
  "expired": false
}
```

`expires_at` is `null` for a perpetual token. `expired` is computed server-side.

## Create

```http
POST /v1/identities
{
  "name": "argocd-plugin",
  "admin": false,
  "default_viewer": true,
  "bindings": {"payments": "viewer"},
  "expires_in": 7776000
}
```

- `expires_in` is optional integer seconds: omitted uses 90 days, `0` means never, `>0` means now plus the value.
- Negative values and values over 10 years return `400 invalid_argument`.
- `201` returns the identity view plus `token` (shown once).

## Update

```http
PUT /v1/identities/{id}
{
  "name": "argocd-plugin",
  "admin": false,
  "default_viewer": true,
  "bindings": {"payments": "viewer"},
  "expires_in": 0
}
```

- `expires_in` omitted preserves the current expiry; `0` makes it perpetual; `>0` sets now plus the value.
- `404 not_found` for an unknown identity.

## Rotate

```http
POST /v1/identities/{id}/rotate
{ "expires_in": 7776000 }
```

- Generates a new token, replaces `token_hash`, invalidates the old token immediately and returns the identity view plus `token` once.
- `expires_in` omitted preserves the mode: perpetual stays perpetual; finite resets to 90 days.
- `0` makes the rotated token perpetual; `>0` sets now plus the value.
- `400 invalid_argument` for the root identity or an invalid TTL.
- `409 conflict` on a token-hash collision; the identity is unchanged.

## List

```http
GET /v1/identities
```

Returns `{"identities": [<identity view>...]}`. Expired identities are included.

## Authentication errors

| HTTP | Code | Meaning |
|---|---|---|
| 401 | `unauthenticated` | missing, unknown, malformed or expired token; the caller gets no distinction |
| 403 | `forbidden` | a non-admin calls an identity-management route |
| 400 | `invalid_argument` | bad `expires_in`, root rotation, invalid name/bindings |
| 409 | `conflict` | rotation collides with an existing token hash |

Expired authentication emits an audit event with `op: auth_expired`, `decision: deny`, the identity ID/name, and no token material.

## CLI

```bash
ans token create --name argocd-plugin --project payments:viewer --expires-in 720h
ans token create --name legacy-service --project payments:viewer --no-expiry
ans token list          # includes expires_at or "never"
ans token rotate <id>   # prints the new token once
```

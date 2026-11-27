# Token Lifecycle Data Model

## Stored identity

`authz.Identity` gains one optional field; the storage schema and buckets do not change.

```json
{
  "id": "32-hex",
  "name": "argocd-plugin",
  "admin": false,
  "default_viewer": true,
  "bindings": {"payments": "viewer"},
  "token_hash": "hex",
  "created_at": "2026-11-27T00:00:00Z",
  "expires_at": "2027-02-25T00:00:00Z"
}
```

- `expires_at` is RFC3339 UTC. Omitted or `null` means the token never expires.
- `expired` is computed from `expires_at` and the server clock; it is not persisted.
- `last_used_at` is not part of this feature.
- `token_hash` remains the only credential material stored.

## Compatibility

- Schema stays `3`; no migration, backfill or new bucket/index.
- Existing records decode with `expires_at = nil` and keep working forever.
- Logical backups and Raft snapshots serialize the field when set; old backups restore as perpetual.
- Old clients ignore the extra JSON field.

## Rules

- Default TTL for a new finite token: 90 days.
- Maximum accepted TTL: 10 years; API values are integer seconds.
- `0` explicitly means perpetual.
- Rotation writes a new `token_hash`; the store removes the old hash index and adds the new one.
- Expired identities remain stored, listed and editable; they are not deleted automatically.

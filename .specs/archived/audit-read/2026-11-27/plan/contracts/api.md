# Audit Read API Contract

All routes are under `/v1`, require a bearer token, and are admin/root only.

## List audit events

```http
GET /v1/audit?limit=100&cursor=<opaque>&op=reveal&decision=deny&caller=alice&project=payments&secret=database&from=2026-11-01T00:00:00Z&to=2026-11-30T23:59:59Z
```

| Query | Meaning |
|---|---|
| `limit` | 1–500, default 100 |
| `cursor` | opaque cursor from the previous response |
| `op` | exact operation, e.g. `reveal`, `identity_rotate` |
| `decision` | `allow` or `deny` |
| `caller` | caller name |
| `caller_id` | caller identity ID |
| `project`, `secret` | exact scope |
| `request_id` | exact request ID |
| `from`, `to` | RFC3339 time bounds, inclusive |

- Results are newest-first.
- All filters are ANDed; empty filters are ignored.
- A follower forwards the request to the leader.
- `503 not_ready` when no leader/quorum; `400 invalid_argument` for a bad limit, time or cursor; `403 forbidden` for non-admin.

Response:

```json
{
  "events": [
    {
      "id": 42,
      "ts": "2026-11-27T10:00:00.123456789Z",
      "request_id": "req-...",
      "op": "reveal",
      "caller": "alice",
      "caller_id": "32-hex",
      "project": "payments",
      "secret": "database",
      "field": "password",
      "decision": "allow",
      "revision": 7,
      "duration_ms": 3
    }
  ],
  "next_cursor": "opaque-or-null",
  "retention": {
    "max_events": 10000,
    "max_age": "2160h0m0s"
  }
}
```

- `next_cursor` is `null` when no older retained events match.
- No values, tokens, keys or plaintext appear in the response.
- Reading audit is itself audited (`op: audit_read`, `decision: allow`); the resulting event appears on the next read, not retroactively in the current page.

## CLI

No CLI command in v1; the API and the admin Audit page are the read surface.

## UI

- Admin-only route and navigation entry.
- List columns: time, operation, decision, caller, project/secret, duration.
- Filters for operation, decision, caller, project, secret and time range.
- Cursor-based "Load older" pagination; detail panel shows the full value-free event.
- Non-admin users neither see the navigation entry nor can call the API.

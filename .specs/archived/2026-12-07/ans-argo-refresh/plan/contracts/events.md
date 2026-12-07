# Event Contract: argo_refresh Audit

The backend appends one audit event per application after the final refresh
attempt. Values never appear in the event.

```json
{
  "op": "argo_refresh",
  "application": "blackbox-exporter",
  "app_namespace": "argocd",
  "project": "payments",
  "secret": "database",
  "field": "password",
  "decision": "allow",
  "caller": "alice",
  "request_id": "req-...",
  "duration_ms": 42
}
```

Fields:

| Field | Meaning |
|---|---|
| `op` | always `argo_refresh` |
| `application` | Application name |
| `app_namespace` | Application namespace (additive audit field) |
| `project` / `secret` / `field` | changed reference that triggered the refresh |
| `decision` | `allow` on success, `error` on final failure |
| `caller` | actor from the secret write; refresh worker does not invent a value |
| `request_id` | secret-write request id when available |
| `duration_ms` | Argo API call duration |

Rules:

- One event per application per final refresh result; retries are not emitted
  separately.
- A 404 that removes an application from the index is an `error` event with the
  application named; the index cleanup is logged.
- No secret value, token, Argo URL credentials or rendered manifest content is
  recorded.
- Existing audit retention and newest-first listing apply unchanged.
- `application` / `app_namespace` are additive fields; old readers ignore them.

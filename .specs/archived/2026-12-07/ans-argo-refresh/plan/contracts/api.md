# API Contract: Application Reference Registration

## POST /v1/applications/refs

Authenticated with the same bearer token as `/v1/resolve`. The endpoint records
which Argo CD application source rendered which Anchor Safe fields. It carries
no secret values and is safe to retry.

Request:

```json
{
  "application": {
    "name": "blackbox-exporter",
    "namespace": "argocd",
    "project": "default",
    "source": {
      "repo": "https://git.example.com/values.git",
      "path": "helm/blackbox-exporter",
      "revision": "HEAD"
    }
  },
  "refs": [
    "payments/database#password"
  ]
}
```

- `application.name` is required and comes from `ARGOCD_APP_NAME`.
- `application.namespace` is the Application namespace, not the destination
  namespace; default it from backend configuration (`argocd.appNamespace`).
- `application.project` comes from `ARGOCD_APP_PROJECT_NAME`.
- `source.repo`, `source.path` and `source.revision` come from the CMP source
  environment; they form the multi-source key.
- `refs` are normalized `project/secret#field` strings. An empty array clears
  the source entry.
- Unknown or malformed refs are rejected with `400 invalid_reference`; a
  missing application/source field is `400 invalid_request`.

Response:

```text
204 No Content
```

Errors:

| Status | Code | Meaning |
|---|---|---|
| 400 | `invalid_request` / `invalid_reference` | malformed body or ref |
| 401 | `unauthenticated` | missing/invalid token |
| 503 | `store_unavailable` | no quorum or reference store disabled |

Behaviour:

- Idempotent: the request replaces refs for the application/source key.
- Best-effort from the plugin: a failed registration must not fail the render.
- Registration is allowed even when a later resolve fails, so a missing field
  can trigger a refresh when it is created.
- The endpoint never returns or logs secret values.

## Configuration

Backend:

```text
ANS_ARGOCD_REFRESH_ENABLED=false
ANS_ARGOCD_URL=https://argocd-server.argocd.svc
ANS_ARGOCD_TOKEN_FILE=/etc/ans/argocd-token
ANS_ARGOCD_APP_NAMESPACE=argocd
ANS_ARGOCD_REFRESH_DEBOUNCE=10s
ANS_ARGOCD_REFRESH_CONCURRENCY=4
ANS_ARGOCD_REFRESH_TIMEOUT=30s
ANS_ARGOCD_REFRESH_RETRIES=5
```

The token is read from a Secret, never from Git. Enabling refresh requires the
reference store and an Argo token with `applications, get, */*`.

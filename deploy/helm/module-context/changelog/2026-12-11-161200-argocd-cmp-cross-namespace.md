### 2026-12-11 — CMP placement and Anchorage startup probe

- The CMP ConfigMap follows `argocd.namespace`, so a repo-server in `argocd` sees it.
- `existingSecret` renders no cross-namespace RBAC.
- With Anchorage enabled the backend gets a `/healthz` startup probe (600s) so liveness does not restart a moored backend.

Card: argocd-cmp-cross-namespace

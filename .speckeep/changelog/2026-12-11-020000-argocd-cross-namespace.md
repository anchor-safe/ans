### 2026-12-11 — Argo CD plugin across namespaces

- The chart can install the backend outside the Argo CD namespace while the plugin sidecar runs in `argocd.namespace`.
- The scoped token is created in the repo-server namespace; the root token never leaves the release namespace, and cross-namespace without a scoped token fails to render.
- Same-namespace installs are unchanged.

Card: argocd-cross-namespace

### 2026-12-11 — Argo CD plugin across namespaces

- Added `argocd.namespace` and `argocd.pluginToken.existingSecret`; cross-namespace installs now create the scoped plugin token in the Argo CD namespace.
- Split `ANS_NAMESPACE` (release, root token) from `PLUGIN_NAMESPACE` (repo-server, output Secret) in the bootstrap and cleanup Jobs.
- Added a narrow Role/RoleBinding in the Argo CD namespace and fail-closed rendering without a scoped token; same-namespace output is unchanged.

Card: argocd-cross-namespace

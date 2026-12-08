### 2026-12-08 — Bootstrap a scoped ans plugin token

- Added optional `argocd.pluginToken` values and a post-install/upgrade Job that
  creates or updates a scoped ans identity and writes `<fullname>-plugin-token`.
- The repo-server sidecar reads the plugin Secret instead of the root token when
  bootstrap is enabled; default remains off.
- Chart/app/plugin version is 0.2.0.

Card: ans-plugin-token-bootstrap

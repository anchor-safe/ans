# Argo CD plugin across namespaces — evidence

Date: 2026-12-11
Branch: `feature/argocd-cross-namespace`

## Gates

| Gate | Result |
|---|---|
| `make helm-lint` (lint + Anchorage + Argo render checks) | pass |
| `helm template` same/cross/existing/fail modes | pass |
| `make verify` | pass |
| `make ui-check` | pass, 110 tests |

## AC evidence

### AC-001 Same namespace unchanged

- `test/helm/argocd-cross-namespace.sh` renders `-n ans` with `pluginToken.bootstrap=true` and asserts `PLUGIN_NAMESPACE=ans`, no cross-namespace Role and the root-token path when bootstrap is off.

### AC-002 Cross namespace token and patch

- The same script renders `-n ans --set argocd.namespace=argocd --set argocd.pluginToken.bootstrap=true` and asserts `PLUGIN_NAMESPACE=argocd`, `ANS_NAMESPACE=ans`, a Role/RoleBinding in `argocd`, `resourceNames` limited to `ans-anchor-safe-plugin-token`, and the patch Secret reference.
- `deploy/helm/files/plugin-token-bootstrap.sh` writes/reads the output Secret in `PLUGIN_NAMESPACE` and reads the root token from `ANS_NAMESPACE`.

### AC-003 Existing scoped token

- The script renders with `pluginToken.existingSecret=my-plugin-token` and asserts the patch uses that name, with no bootstrap Job and no cross-namespace RBAC.

### AC-004 Fail closed without a token

- The script asserts `helm template` fails with `cross-namespace Argo CD requires ...` when neither bootstrap nor existingSecret is set.

### AC-005 Guided install

- `docs/argo.md` has a cross-namespace install section with values and the patch command.
- `docs/quickstart.md` shows the same values and no longer suggests a manual Secret copy.

## Limits

- No live Argo CD install was run; proof is the rendered manifests and the render script. A real `argocd-repo-server` patch remains a manual step, as before.
- Helm needs permission to create a Role/RoleBinding in the Argo CD namespace.
- The scoped token is created in `argocd.namespace`; the root token is never copied.

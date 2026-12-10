# Argo CD plugin across namespaces

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md, docs/argo.md

## Scope Snapshot

- In scope: install the chart in its own namespace while the Argo CD repo-server (and the ans plugin sidecar) runs in the Argo CD namespace, with the scoped plugin token available there.
- Out of scope: auto-applying the repo-server patch, auto-discovering the Argo CD namespace, multiple Argo CD instances, cross-namespace refresh tokens.

## Goal

An operator can install `ans` in `ans` and Argo CD in `argocd` without copying Secrets by hand: the chart creates the scoped plugin token in `argocd`, grants its bootstrap Job the narrow RBAC it needs there, and the rendered patch works when applied in `argocd`.

## Requirements

- RQ-001 Add `argocd.namespace`, defaulting to the release namespace, so the chart knows where the repo-server runs.
- RQ-002 Add `argocd.pluginToken.existingSecret` for an externally managed scoped token in the Argo CD namespace.
- RQ-003 When `argocd.namespace` differs from the release namespace, the plugin token bootstrap Job must write the Secret in `argocd.namespace` and keep reading the root token from the release namespace.
- RQ-004 The cleanup Job must delete the managed plugin Secret in `argocd.namespace`.
- RQ-005 The bootstrap ServiceAccount must get a Role/RoleBinding in `argocd.namespace` limited to the plugin Secret.
- RQ-006 Same-namespace installs must render and behave exactly as before.
- RQ-007 Cross-namespace without a scoped token (`bootstrap=false` and no `existingSecret`) must fail with a clear message instead of rendering a broken patch.
- RQ-008 Update the repo-server patch placeholder, NOTES, docs and quickstart; add render tests for same-namespace, cross-namespace, `existingSecret` and the failure case.

## Non-Goals

- Applying the repo-server patch automatically.
- Guessing the Argo CD namespace from a running Argo CD installation.
- Copying the root token into the Argo CD namespace.
- Supporting multiple Argo CD instances from one release.

## Acceptance Criteria

### AC-001 Same namespace unchanged

- Why: the existing install path must keep working.
- **Given** `argocd.namespace` empty, **When** the chart renders with `argocd.enabled=true`, **Then** the plugin Secret stays in the release namespace, the bootstrap Job reads the root token there and no cross-namespace Role is created.
- Evidence: `test/helm/argocd-cross-namespace.sh`.

### AC-002 Cross namespace token and patch

- Why: the sidecar's `secretKeyRef` is namespace-local.
- **Given** release namespace `ans` and `argocd.namespace=argocd`, **When** the chart renders with `pluginToken.bootstrap=true`, **Then** the patch references the plugin Secret name, the bootstrap Job gets `PLUGIN_NAMESPACE=argocd`, `ANS_NAMESPACE=ans`, and a Role/RoleBinding in `argocd` grants the ServiceAccount access to that Secret.
- Evidence: `test/helm/argocd-cross-namespace.sh`.

### AC-003 Existing scoped token

- Why: some teams manage the token outside Helm.
- **Given** `pluginToken.existingSecret=my-plugin-token` with a cross-namespace setup, **When** the chart renders, **Then** the patch uses that Secret and no bootstrap/cleanup Job or cross-namespace Role is rendered.
- Evidence: `test/helm/argocd-cross-namespace.sh`.

### AC-004 Fail closed without a token

- Why: a rendered patch that cannot resolve its Secret is worse than a clear error.
- **Given** a cross-namespace setup with `bootstrap=false` and no `existingSecret`, **When** the chart renders, **Then** it fails with an explicit message.
- Evidence: `test/helm/argocd-cross-namespace.sh`.

### AC-005 Guided install

- Why: operators must know to apply the patch in the Argo CD namespace.
- **Given** the docs, **When** an operator installs `ans` in `ans` and Argo CD in `argocd`, **Then** `docs/argo.md` and the quickstart show the values and the patch command for `argocd`.
- Evidence: `docs/argo.md`, `docs/quickstart.md`.

## Assumptions

- Helm has permission to create a Role/RoleBinding in the Argo CD namespace.
- The scoped plugin token is preferable to copying the root token; the latter is not supported cross-namespace.
- The repo-server patch stays a manual step because the chart does not own a third-party Deployment.

## Open Questions

none — cross-namespace with a scoped token was chosen.

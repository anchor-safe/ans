# Argo CD plugin across namespaces Tasks

## Phase Contract

Inputs: `spec.md`, Helm/Argo module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the change would copy the root token across namespaces or auto-patch the repo-server.

## Surface Map

| Surface | Tasks |
|---------|-------|
| deploy/helm/values.yaml, _helpers.tpl | T1.1 |
| deploy/helm/files/plugin-token-bootstrap.sh, templates/plugin-token-bootstrap.yaml | T2.1 |
| deploy/helm/templates/plugin-token-rbac.yaml | T2.2 |
| deploy/helm/templates/repo-server-patch.yaml, NOTES.txt | T3.1 |
| test/helm/argocd-cross-namespace.sh, Makefile, .github/workflows/ci.yml | T4.1 |
| docs, module contexts, changelog | T5.1 |
| gates, evidence | T5.2 |

## Implementation Context

- MVP Slice: `argocd.namespace=argocd` + `pluginToken.bootstrap=true` while the release stays in `ans`.
- Acceptance Boundaries: AC-001..AC-005.
- Key Rules: never copy the root token; scoped plugin token only; fail closed without a token; same-namespace output unchanged.
- Data/Domain Invariants: `ANS_NAMESPACE` is the release namespace (root token), `PLUGIN_NAMESPACE` is the Argo CD namespace (output Secret).
- Contracts/Protocols: patch ConfigMap lives in the release namespace; the Secret reference resolves in the repo-server namespace.
- Proof Signals: `helm template` assertions in both modes.
- Out of Scope: auto-apply, auto-discovery, multi-Argo.
- DEC-001: `argocd.namespace` defaults to the release namespace.
- DEC-002: cross-namespace requires `pluginToken.bootstrap=true` or `existingSecret`.
- DEC-003: the scoped token is created in the Argo CD namespace; the root token stays in the release namespace.

## Phase 1: Values and resolution

Goal: resolve the Argo CD namespace and plugin Secret name in one place.

- [x] T1.1 Add `argocd.namespace` and `pluginToken.existingSecret`, plus helpers for the effective namespace, secret name and validation. Touches: deploy/helm/values.yaml, deploy/helm/templates/_helpers.tpl, deploy/helm/templates/repo-server-patch.yaml
      Proof: code deploy/helm/templates/_helpers.tpl

## Phase 2: Token bootstrap

Goal: create and clean the scoped token in the Argo CD namespace.

- [x] T2.1 Split `ANS_NAMESPACE` and `PLUGIN_NAMESPACE` in the bootstrap script, Job and cleanup Job. Touches: deploy/helm/files/plugin-token-bootstrap.sh, deploy/helm/templates/plugin-token-bootstrap.yaml
      Proof: code deploy/helm/files/plugin-token-bootstrap.sh
- [x] T2.2 Add the cross-namespace Role/RoleBinding for the bootstrap ServiceAccount, limited to the plugin Secret. Touches: deploy/helm/templates/plugin-token-rbac.yaml
      Proof: code deploy/helm/templates/plugin-token-rbac.yaml

## Phase 3: Patch and notes

Goal: make the applied patch and instructions target the Argo CD namespace.

- [x] T3.1 Point the patch at the resolved plugin Secret and update NOTES with separate release/Argo namespaces. Touches: deploy/helm/templates/repo-server-patch.yaml, deploy/helm/templates/NOTES.txt
      Proof: code deploy/helm/templates/repo-server-patch.yaml

## Phase 4: Tests

Goal: prove all four render modes.

- [x] T4.1 Add the render script for same-namespace, cross-namespace, existingSecret and the fail-closed case; wire it into `helm-lint` and CI. Touches: test/helm/argocd-cross-namespace.sh, Makefile, .github/workflows/ci.yml
      Proof: code test/helm/argocd-cross-namespace.sh

## Phase 5: Documentation and close

Goal: document the setup and close the package.

- [x] T5.1 Update `docs/argo.md`, `docs/quickstart.md`, Helm/Argo module contexts and changelogs. Touches: docs/argo.md, docs/quickstart.md, deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/, test/module-context/context.md, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/argo.md
- [x] T5.2 Run the render script, `make helm-lint`, `make verify`, `make ui-check` and `speckeep check`; record evidence. Touches: .specs/active/argocd-cross-namespace/evidence.md, .specs/active/argocd-cross-namespace/spec.md, .specs/active/argocd-cross-namespace/tasks.md
      Proof: manual .specs/active/argocd-cross-namespace/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T4.1
- AC-002 -> T1.1, T2.1, T2.2, T3.1, T4.1
- AC-003 -> T1.1, T4.1
- AC-004 -> T1.1, T4.1
- AC-005 -> T3.1, T5.1

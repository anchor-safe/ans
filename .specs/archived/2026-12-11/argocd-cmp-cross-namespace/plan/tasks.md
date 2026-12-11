# Argo CMP and prefixed readiness fixes Tasks

## Phase Contract

Inputs: `spec.md`, Helm/API/UI module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the fix would claim the host root or change the kubelet probe contract.

## Surface Map

| Surface | Tasks |
|---------|-------|
| deploy/helm/templates/cmp-configmap.yaml, test/helm/argocd-cross-namespace.sh | T1.1 |
| deploy/helm/templates/backend-statefulset.yaml, docs/argo.md, docs/quickstart.md | T1.2 |
| internal/api/router.go, internal/api/basepath_test.go, ui/src/api.ts, ui/src/api.test.ts, ui/vite.config.ts | T2.1 |
| docs/runbook.md, module contexts, changelog | T2.2 |
| live cluster validation, evidence | T3.1 |

## Implementation Context

- Key Rules: root probes stay for kubelet and cluster health; the prefix is a second path, not a replacement; ingress keeps `/` free.
- Data/Domain Invariants: the CMP ConfigMap must be co-located with the repo-server; the scoped plugin token stays in `argocd`.
- Contracts/Protocols: `/healthz`, `/readyz` and `<basePath>/healthz`, `<basePath>/readyz`; CMP plugin name `ans`.
- Proof Signals: render script, Go/UI unit tests, live k3s log.
- Out of Scope: Argo CD upgrades, new plugin commands, root path ownership.
- DEC-001: the CMP ConfigMap follows `argocd.namespace`, not the release namespace.
- DEC-002: prefixed health paths are added alongside the root, never instead of it.
- DEC-003: the ingress never adds host-root probe routes.

## Phase 1: Cross-namespace install

Goal: the CMP ConfigMap and install order work with Argo CD in another namespace.

- [x] T1.1 Move the CMP ConfigMap to the Argo CD namespace and assert both same- and cross-namespace renders. Touches: deploy/helm/templates/cmp-configmap.yaml, test/helm/argocd-cross-namespace.sh
      Proof: code deploy/helm/templates/cmp-configmap.yaml
- [x] T1.2 Add the backend startup probe and document the two-phase Anchorage install. Touches: deploy/helm/templates/backend-statefulset.yaml, docs/argo.md, docs/quickstart.md
      Proof: code deploy/helm/templates/backend-statefulset.yaml

## Phase 2: Prefixed readiness

Goal: a prefix-only deployment reports Ready and leaves the host root alone.

- [x] T2.1 Serve health/readiness under `basePath`, read it from the UI, and keep the ingress out of the host root. Touches: internal/api/router.go, internal/api/basepath_test.go, ui/src/api.ts, ui/src/api.test.ts, ui/vite.config.ts, docs/runbook.md
      Proof: test internal/api/basepath_test.go
- [x] T2.2 Update module contexts and write changelog fragments. Touches: deploy/helm/module-context/context.md, internal/api/module-context/context.md, ui/module-context/context.md, test/module-context/context.md, deploy/helm/module-context/changelog/, internal/api/module-context/changelog/, ui/module-context/changelog/, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs deploy/helm/module-context/context.md

## Phase 3: Prove on the cluster

Goal: the real install behaves as specified.

- [x] T3.1 Run the render/unit gates and record the live k3s validation. Touches: .specs/active/argocd-cmp-cross-namespace/live-verify.log
      Proof: manual .specs/active/argocd-cmp-cross-namespace/live-verify.log

## Acceptance Coverage

- AC-001 -> T1.1
- AC-002 -> T1.2
- AC-003 -> T2.1
- AC-004 -> T2.1, T3.1
- AC-005 -> T3.1
- AC-006 -> T1.2, T2.1, T2.2

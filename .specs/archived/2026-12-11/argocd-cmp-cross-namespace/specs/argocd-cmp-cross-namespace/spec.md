# Argo CMP and prefixed readiness fixes

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md, internal/api/module-context/context.md, ui/module-context/context.md

## Scope Snapshot

- In scope: CMP ConfigMap placement for a cross-namespace Argo CD install, a backend startup probe while Anchorage is moored, two-phase install docs, and health/readiness under `basePath` for prefix-only exposure.
- Out of scope: new plugin features, changing Argo CD itself, moving the root probe contract away from kubelet and cluster health.

## Goal

The 0.7.0 test release installs and runs on a real k3s cluster with Argo CD in
another namespace, and a UI published only under `/ans/` reports Ready without
claiming the host root.

## Requirements

- RQ-001 The CMP ConfigMap must live in the Argo CD namespace when `argocd.enabled=true`; a same-namespace install keeps it in the release namespace.
- RQ-002 The `existingSecret` path must not render cross-namespace RBAC.
- RQ-003 With `anchorage.enabled=true` the backend must survive a moored Anchorage start; the chart adds a startup probe and the docs describe the two-phase install.
- RQ-004 `/healthz` and `/readyz` must answer under `basePath` as well as at the root; the UI reads readiness under the prefix.
- RQ-005 Ingress and HTTPRoute must not claim `/readyz` or `/healthz` at the host root.
- RQ-006 Render and unit tests cover the namespace, probe and prefix behavior; docs describe the contract.

## Acceptance Criteria

### AC-001 CMP ConfigMap namespace

- **Given** `argocd.enabled=true` and `argocd.namespace=argocd`, **When** the chart renders, **Then** the CMP ConfigMap and the patch Secret are in `argocd`; a same-namespace render keeps the ConfigMap in the release namespace.
- Evidence: `test/helm/argocd-cross-namespace.sh`.

### AC-002 Startup probe

- **Given** `anchorage.enabled=true`, **When** the backend StatefulSet renders, **Then** it has a `/healthz` startup probe with a 600s budget, so liveness does not restart a backend waiting for the keyset.
- Evidence: `deploy/helm/templates/backend-statefulset.yaml`.

### AC-003 Prefixed readiness

- **Given** `basePath=/ans`, **When** a client requests `/ans/healthz` or `/ans/readyz`, **Then** it gets the same response as the root endpoint; the UI requests `/ans/readyz`.
- Evidence: `internal/api/basepath_test.go`, `ui/src/api.test.ts`.

### AC-004 Root stays free

- **Given** `basePath=/ans` and the chart ingress, **When** the host is requested at `/readyz`, **Then** the chart does not route it; only `/ans/...` is published.
- Evidence: `deploy/helm/templates/ingress.yaml`, `live-verify.log`.

### AC-005 Live cluster

- **Given** the real k3s install with Argo CD in `argocd`, **When** the plugin reads a secret and the UI calls readiness, **Then** the scoped plugin returns the value and `/ans/readyz` returns `ready`, with quorum 3/3.
- Evidence: `live-verify.log`.

### AC-006 Documentation

- **Given** an operator installing with Anchorage, **When** they read the install docs, **Then** the two-phase order and the prefixed health paths are documented.
- Evidence: `docs/argo.md`, `docs/quickstart.md`, `docs/runbook.md`.

## Assumptions

- Kubelet probes and cluster health keep using the root endpoints on the pod.
- The host root may belong to another service; ans publishes only under `basePath`.

## Open Questions

- none

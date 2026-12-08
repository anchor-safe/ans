# Add Ingress and Gateway API exposure

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md
Baseline: worktree:67287622b31177ce

## Goal

Operators can expose the backend from chart values with either a Kubernetes Ingress or a Gateway API HTTPRoute, including hostnames, TLS, annotations, class name, parent references and backend service selection. Both are disabled by default.

Out: creating a Gateway, certificates, DNS, an Ingress controller, or changing the Service contract.

## Acceptance Criteria

- AC-001 Given `ingress.enabled=true` When the chart renders Then an `networking.k8s.io/v1` Ingress is created with the configured class, annotations, TLS and host/path rules pointing at the chart Service and port.
- AC-002 Given `httpRoute.enabled=true` When the chart renders Then a `gateway.networking.k8s.io/v1` HTTPRoute is created with the configured parentRefs, hostnames and rules; empty backend names/ports default to the chart Service and service port.
- AC-003 Given both are disabled When the chart renders Then no Ingress or HTTPRoute exists.
- AC-004 Rendering tests, Helm lint and kubeconform pass; docs show both examples.

## Scope

- In: `deploy/helm/values.yaml`, `deploy/helm/templates/ingress.yaml`, `deploy/helm/templates/httproute.yaml`, `deploy/helm/module-context/context.md`, `deploy/helm/module-context/changelog/`, `test/helm`, `test/module-context/changelog/`, `docs/runbook.md`, `.speckeep/changelog/`.
- Out: Gateway provisioning, cert-manager, DNS, chart version bump (the release is still 0.2.0 if not tagged).

## Tasks

- [x] T1.1 Add `ingress` and `httpRoute` values with safe disabled defaults and full host/path/backend examples. Touches: deploy/helm/values.yaml
      Proof: code deploy/helm/values.yaml
- [x] T1.2 Add the Ingress and HTTPRoute templates with service defaults and optional annotations/TLS/parentRefs. Touches: deploy/helm/templates/ingress.yaml, deploy/helm/templates/httproute.yaml
      Proof: code deploy/helm/templates/ingress.yaml
- [x] T1.3 Render both enabled/disabled cases and assert kinds, service references and absence when off. — Touches: test/helm/networking.sh
      Proof: command exit=0 test/helm/networking.sh
- [x] T1.4 Document both exposure paths and update the Helm module context/changelog. Touches: docs/runbook.md, deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.3
- AC-002 -> T1.1, T1.2, T1.3
- AC-003 -> T1.3
- AC-004 -> T1.3, T1.4

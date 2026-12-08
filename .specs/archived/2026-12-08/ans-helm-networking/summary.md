---
report_type: archive_summary
slug: ans-helm-networking
status: completed
docs_language: en
archived_at: 2026-12-08T15:33:41+03:00
goal: "Operators can expose the backend from chart values with either a Kubernetes Ingress or a Gateway API HTTPRoute, including hostnames, TLS, annotations, class name, parent references and backend service selection. Both are disabled by default."
---

# Archive Summary: ans-helm-networking

- archived_at: 2026-12-08
- status: completed
- goal: Operators can expose the backend from chart values with either a Kubernetes Ingress or a Gateway API HTTPRoute, including hostnames, TLS, annotations, class name, parent references and backend service selection. Both are disabled by default.

## What shipped

- AC-001 Given `ingress.enabled=true` When the chart renders Then an `networking.k8s.io/v1` Ingress is created with the configured class, annotations, TLS and host/path rules pointing at the chart Service and port.
- AC-002 Given `httpRoute.enabled=true` When the chart renders Then a `gateway.networking.k8s.io/v1` HTTPRoute is created with the configured parentRefs, hostnames and rules; empty backend names/ports default to the chart Service and service port.
- AC-003 Given both are disabled When the chart renders Then no Ingress or HTTPRoute exists.
- AC-004 Rendering tests, Helm lint and kubeconform pass; docs show both examples.

## Status

- tasks: 4/4 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ans-helm-networking/do.md
- changes.json


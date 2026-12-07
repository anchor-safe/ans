# internal/metrics — Prometheus metrics

## Purpose

Own the Prometheus registry and the value-free metrics exposed by the backend.

## Responsibilities

- Owns: `Metrics`, HTTP request counters/histograms, readiness/up gauges,
  audit-drop counter and the `/metrics` handler.
- Does not own: HTTP routing, audit storage or secret data.

## How it works

- `New` builds a private registry with the ans metrics plus standard Go/process
  collectors.
- The API middleware records method/status and latency; `readyz` sets `ans_ready`.
- `Handler` serves the Prometheus text format.

## Key files

- `metrics.go` — registry, collectors and handler.

## Contracts

- `ans_http_requests_total{method,status}`.
- `ans_http_request_duration_seconds{method}`.
- `ans_ready`, `ans_up`, `ans_audit_dropped_total`.
- No labels or values may contain secret material, tokens or identities.

## Gotchas

- `/metrics` is unauthenticated like `/healthz`; keep it on the private network.
- Do not add unbounded label values (paths, project names, request IDs).

### 2026-12-08 — Prometheus metrics and request instrumentation

- Added `/metrics` with HTTP request counters/histograms, readiness/up gauges
  and an audit-drop counter; labels never contain secrets or identities.
- The readiness probe updates `ans_ready`; instrumentation wraps the API router.
- Card: ans-ops-hardening

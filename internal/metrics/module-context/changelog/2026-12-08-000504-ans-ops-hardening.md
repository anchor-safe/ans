### 2026-12-08 — Value-free Prometheus registry

- Added a private Prometheus registry with standard Go/process collectors and
  ans HTTP, readiness and audit metrics.
- `/metrics` is unauthenticated and must stay on the private network.
- Card: ans-ops-hardening

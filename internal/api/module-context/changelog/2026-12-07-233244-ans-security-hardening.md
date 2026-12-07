### 2026-12-07 — Registration authorization and capability

- `POST /v1/applications/refs` now requires admin/root or the additive
  `can_register_apps` identity capability plus view access to every referenced
  project/secret; unauthorized calls return `403` and emit a value-free deny audit.
- AppRef source fields reject control characters and overlong values.
- Card: ans-security-hardening

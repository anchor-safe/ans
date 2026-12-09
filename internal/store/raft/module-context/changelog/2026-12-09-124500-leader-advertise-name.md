### 2026-12-09 — Advertise the Raft DNS name, not the resolved IP

- The stream layer returns the configured advertise DNS name from `Addr()`, so
  Raft publishes a stable leader address for HTTP forwarding.
- Resolving the advertise address at startup could pin the previous pod IP
  during a StatefulSet rollout and make followers return `503`.
- Added a unit test for the advertised name.

Card: leader-forward-address

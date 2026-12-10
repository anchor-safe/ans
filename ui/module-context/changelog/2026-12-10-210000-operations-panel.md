### 2026-12-10 — Crow's Nest operations view

- Added the admin-only `/operations` read-only page for Raft cluster, keys, readiness and backup/escrow summaries.
- Added client DTOs for `/v1/cluster`, `/v1/keys/status` and `/readyz`.
- Documented that per-node liveness is intentionally not probed here.

Card: operations-panel

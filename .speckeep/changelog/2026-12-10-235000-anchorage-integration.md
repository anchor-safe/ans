### 2026-12-10 — Anchorage Helm and backend key source

- Added opt-in `anchorage.enabled` Helm resources (Deployment, Service, token Secret, RBAC, PDB, NetworkPolicy) and backend wiring with `--key-source=anchorage` and a memory-backed `/keys`.
- Added the Kubernetes Secret envelope store, one-step `cast-off --init`, and `ans anchorage keyset/replace` for offline rotation.
- Default install is unchanged; a fresh Anchorage install still needs one manual cast off and there is no auto-unseal.

Card: anchorage-integration

### 2026-12-10 — Anchorage Helm integration

- Added `anchorage.enabled` with a two-replica Deployment, Service, token Secret, Role/RoleBinding, PDB and ingress-only NetworkPolicy.
- With Anchorage enabled the StatefulSet skips `copy-key`/`drop-anchor`, mounts a memory-backed `/keys` and starts with `--key-source=anchorage`.
- Default install keeps the existing keyset Secret path; `restore.enabled` is rejected with Anchorage until the restore init container can fetch the keyset.

Card: anchorage-integration

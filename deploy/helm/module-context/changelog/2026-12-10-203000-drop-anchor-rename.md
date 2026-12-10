### 2026-12-10 — Drop-anchor key provisioning

- Renamed the Helm key profile Job, ServiceAccount, Role and RoleBinding from `keygen` to `drop-anchor`.
- Renamed the Compose `init-key` service to `drop-anchor` in single-node and Raft3 files.
- The CLI `--init-key` flag and `<fullname>-key` Secret name are unchanged.

Card: key-rotation

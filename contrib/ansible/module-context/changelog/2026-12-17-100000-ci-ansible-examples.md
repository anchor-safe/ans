### 2026-12-17 — Ansible lookup plugin

- Added `contrib/ansible/plugins/lookup/ans.py` using the existing batch `/v1/resolve` API with environment/token-file configuration and fail-closed errors.
- Supports one or more `project/env/secret#field` terms, optional CA bundle/timeout, and never includes tokens or values in errors.

Card: ci-ansible-examples

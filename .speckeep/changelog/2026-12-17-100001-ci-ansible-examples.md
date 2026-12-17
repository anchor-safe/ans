### 2026-12-17 — GitLab CI and Ansible examples

- Added single-job GitLab CI example (`examples/gitlab-ci/`) using masked `ANS_TOKEN`, `ans resolve`, fail-closed apply and no artifacts.
- Added pure-Python Ansible lookup plugin `contrib/ansible/plugins/lookup/ans.py` using `/v1/resolve`, plus runnable playbook/template/config under `examples/ansible/` with `no_log: true`.
- Documented token scoping, TLS/CA, b64/Jinja transforms and cleanup; no backend API changes.

Card: ci-ansible-examples

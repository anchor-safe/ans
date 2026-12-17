# contrib/ansible — Ansible lookup plugin

## Purpose

Give Ansible playbooks and Jinja templates a native way to read Anchor Safe
secrets without shelling out to the CLI or storing values in Git.

## Responsibilities

- Owns: the `ans` lookup plugin under `plugins/lookup/ans.py`, its `/v1/resolve`
  HTTP client, environment/kwarg configuration and error mapping.
- Does not own: the Anchor Safe HTTP API, reference grammar or the CLI; the
  plugin deliberately calls the existing batch resolve endpoint.

## How it works

- `lookup('ans', 'project/env/secret#field')` parses one or more references,
  sends one `POST /v1/resolve` request, and returns values in term order.
- `ANS_BACKEND` (or `backend` kwarg) selects the server; `ANS_TOKEN_FILE` or
  `ANS_TOKEN` supplies the viewer token; optional `ANS_CA_FILE`/`ca_file` adds a
  custom CA bundle; `timeout` defaults to 30 seconds.
- Missing/forbidden references and HTTP/network errors raise `AnsibleError`
  (fail closed) without including the token or secret values.

## Key files

- `plugins/lookup/ans.py` — lookup plugin and small HTTP client.

## Contracts

- Reference grammar: `project/env/secret#field`; an outer `<ans:...>` wrapper is
  accepted only without operation suffixes. Use Jinja filters for `b64encode`,
  `to_json`, hashing and similar transformations.
- Environment: `ANS_BACKEND`, `ANS_TOKEN`, `ANS_TOKEN_FILE`, `ANS_CA_FILE`,
  `ANS_HTTP_TIMEOUT`.
- No secret value is printed or included in errors; consuming tasks must use
  `no_log: true`.

## Gotchas

- Ansible lookup plugins run on the controller/execution environment, not on
  managed hosts; the controller needs network access to the backend.
- Never put the token in playbook YAML; pass it via environment/secret manager
  or an `ANS_TOKEN_FILE` path.
- `no_log: true` hides task output but does not protect files written by a
  template; keep rendered files `0600` and remove them when no longer needed.

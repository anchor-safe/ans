### 2026-12-10 — Project → environment → secret hierarchy

- Added env CRUD (`/v1/projects/{p}/envs`) and env-scoped secret/field/reveal routes.
- Project responses nest `envs` with description, creation time and secrets; project summaries add `env_count`.
- Env authz covers project, `project/env` and `project/env/secret`; empty-env deletion returns `env_not_empty`.

Card: project-env-secret

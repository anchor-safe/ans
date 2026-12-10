### 2026-12-10 — Project → environment → secret hierarchy

- `ans env create|delete` manages environments; `secret`, `set`, `get`, `delete`, `secrets`, `fields` and `generate` accept `project/env/secret#field`.
- `token create` accepts project, `--env project/env` and `--secret project/env/secret` scopes.
- `ans resolve` forwards the parsed environment to `/v1/resolve`.

Card: project-env-secret

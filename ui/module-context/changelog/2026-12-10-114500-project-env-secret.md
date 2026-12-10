### 2026-12-10 — Project → environment → secret hierarchy

- Routes are `/projects/{p}/envs/{e}` and `/projects/{p}/envs/{e}/secrets/{s}` with env tabs and env create/delete.
- Permissions resolve project, environment and secret roles; Access edits all three binding scopes with suggestions.
- Audit filters and event scope labels show the environment; Projects shows env and secret counts.

Card: project-env-secret

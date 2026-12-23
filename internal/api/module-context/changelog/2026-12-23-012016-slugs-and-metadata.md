### 2026-12-23 — Slugs and metadata API

- Legacy create `{name}` keeps slug semantics; new creates accept `slug` + `display_name` (+ metadata) and duplicate slugs return 409 with `suggested_slug`.
- Views expose `slug`, `display_name` and metadata while preserving legacy fields; `PATCH` metadata endpoints audit `project_metadata`/`env_metadata`/`secret_metadata`; field writes/copy preserve metadata.

Card: slugs-and-metadata

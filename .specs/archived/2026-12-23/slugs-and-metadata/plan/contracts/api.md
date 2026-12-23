# API Contract

## API-001 Entity views (Project/Env/Secret)

- `GET /v1/projects` and `GET /v1/projects/{project}` add `slug`, `display_name`, `description`, `owner`, `tags`, `created_at`, `created_by`, `updated_at`, `updated_by` to project/env/secret views while preserving legacy `name`/`project`/`env`/`secret` values as slugs. Missing metadata is empty and `display_name` falls back to slug.
- `GET /v1/projects/{p}/envs/{e}/secrets/{s}` and create responses add `slug`, `display_name` and metadata fields without changing existing field/value responses.
- Related: AC-001, AC-003.

## API-002 Creates and slug conflicts

- Existing `POST /v1/projects`, `POST /v1/projects/{p}/envs`, `POST /v1/projects/{p}/envs/{e}/secrets` continue accepting legacy `{"name":"<slug>"}`. New requests use `{"slug":"<slug>","display_name":"<free-form name>", ...metadata}`; if `slug` is absent `name` is the slug, and if `display_name` is absent it defaults to `slug`.
- Duplicate project/env/secret slug returns `409` with `error.code=conflict` and `error.details={"slug":"...","suggested_slug":"<slug>-2"}` (same legacy status/code, additive details).
- Related: AC-003, AC-004.

## API-003 Metadata PATCH

- `PATCH /v1/projects/{project}`, `PATCH /v1/projects/{p}/envs/{env}`, `PATCH /v1/projects/{p}/envs/{e}/secrets/{secret}` accept any subset of `{display_name, description, owner, tags}` (pointer presence distinguishes omitted; empty values clear/reset display to slug). Requires editor/admin permission (`project/env/secret_metadata`); unknown fields rejected; index revision bumps; audit ops `project_metadata`, `env_metadata`, `secret_metadata`; response is metadata view; no secret values are read or returned.
- Secret field writes and copy preserve metadata; overwrite copy preserves target metadata; new copy inherits source metadata with new actor/timestamps.
- Related: AC-002.

## Notes

- `display_name` is bounded printable text; descriptions keep the existing 256-byte limit for env compatibility; owner max 256 chars; tags max 32 items, each ≤64 chars, trimmed/deduplicated.
- Slugs are immutable and validated with existing project/env/secret patterns.

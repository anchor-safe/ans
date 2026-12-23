# Slugs and metadata Plan

## Goal

Add stable per-level slugs (existing keys) and optional metadata in the encrypted project index, expose additive API fields/endpoints, and generate slugs in UI create dialogs with collision suggestions. Ship under 0.9.0 and verify via Compose.

## Implementation Surfaces

- `internal/model/model.go`: metadata fields/validation helpers on `Index`, `EnvMeta`, `SecretMeta`.
- `internal/api/projects.go`, `secrets.go`, `handlers.go`, `router.go`, new `metadata.go`/`slugs.go`: create legacy/new parsing, conflict suggestions, PATCH metadata, views/response fields, metadata preservation.
- `ui/src/api.ts`, `ui/src/slug.ts`, `ui/src/hooks/useSlugDraft.ts`, `ui/src/components/SlugFields.tsx`, `SecretMetadataDialog.tsx`, create dialogs/list/detail/quick-open updates.
- Tests under `internal/model`, `internal/api`, `internal/store`, `ui/src`; `test/compose-slugs-metadata-smoke.sh`.
- Release metadata `deploy/helm`, `deploy/plugin`, tests, docs/examples to 0.9.0.

## Data and Contracts

- Storage: no schema/bucket change; `display_name`, `description`, `owner`, `tags`, `created_*`, `updated_*` are `omitempty` fields on existing encrypted index structs. Legacy keys are slugs.
- API: legacy `name`/`project`/`env`/`secret` fields stay slugs; add `slug`, `display_name`, metadata; create accepts legacy `name` or `slug`+`display_name` (+ optional metadata); PATCH metadata endpoints return metadata only; conflicts 409 `details.suggested_slug`.
- UI: Name is `display_name`, Slug is `slug`; generated slug transliterates Cyrillic/ASCII, conflicts suggest `-2`, `-3`; new references/copy paths use slugs.

## Decisions

- DEC-001 Keep self-hosted package simple by not adding slug rename; slug is immutable, display names editable.
- DEC-002 Keep 0.8.0 API fields `name=slug`; expose display name as `display_name` instead of changing `name` semantics.
- DEC-003 Server computes conflict suggestion on 409 from current metadata; UI also computes it from loaded lists for immediate feedback.
- DEC-004 Preserve metadata on field writes and overwrite-copy; new copy inherits source metadata with fresh creation actor/timestamps.

## Validation

- `make verify`, `make ui-check`, `make helm-lint`, `test/helm/plugin-token-bootstrap.sh`.
- Compose smoke script: build/start backend with fresh dev store, exercise legacy + new behaviors and UI embedded endpoint, clean up.

## Constitution Compliance

- no conflicts: metadata/value-free audit, fail-closed auth, no plaintext storage changes.

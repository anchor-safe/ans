# Project, environment and secret slugs and metadata

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/store/module-context/context.md, ui/module-context/context.md

## Scope Snapshot

- In scope: immutable slugs and editable display metadata for projects, environments and secrets; additive API fields/methods; UI slug generation with collision suggestions; 0.9.0 release metadata; Compose verification.
- Out of scope: changing existing storage schema/buckets, renaming slugs in place, value-field changes, automatic metadata sync from Argo, tag-based access control, production repos.

## Goal

Give every project, environment and secret a stable technical slug and a free-form display name plus useful metadata (description, owner, tags, actors/timestamps), while keeping all 0.8.0 URLs, refs, requests and data readable. In the UI, creating an entity generates its slug from the name and suggests an available variant when taken.

## Primary User Flow

1. An admin/editor opens a create dialog, types a free-form name (Cyrillic/emoji/punctuation allowed), sees a valid slug generated automatically, and can edit the slug manually; if it is taken the UI shows the conflict and an available suggestion (and applies a server suggestion after 409).
2. Lists, headers and quick open show display names and slugs; URLs, CLI and `<ans:project/env/secret#field>` references keep using slugs.
3. An editor updates a secret's display name, description, owner and tags; existing field edits preserve metadata and the data schema stays compatible.

## Context

- Existing project/env/secret keys are already restricted lowercase identifiers; they remain immutable slugs with no migration.
- `SecretMeta`/`EnvMeta`/`Index` live inside the encrypted project index; adding optional JSON fields needs no new bucket, schema bump or backup format change.
- 0.8.0 is already released; this work prepares 0.9.0. Existing legacy create requests use `name` as the slug and existing project/env responses expose `name` as slug.

## Requirements

- RQ-001 Keep existing keys as immutable slugs; add optional value-free metadata to an encrypted project index for project, env and secret: `display_name`, `description`, `owner`, `tags`, `created_at`, `created_by`, `updated_at`, `updated_by`. Missing display names fall back to slug; old records and backups load without migration; schema stays 4.
- RQ-002 Preserve metadata across field writes, field PUTs and secret copy; metadata updates use `PATCH /v1/projects/{p}`, `PATCH /v1/projects/{p}/envs/{e}`, `PATCH /v1/projects/{p}/envs/{e}/secrets/{s}` with editor/admin permission and audit operations `project_metadata`/`env_metadata`/`secret_metadata`; no secret values are decrypted/returned.
- RQ-003 API responses expose `slug`, `display_name` and metadata for project/env/secret while keeping legacy fields (`name`, `project`, `env`, `secret`) as slug-compatible values. Creates accept legacy `{name}` as slug or new `{slug, display_name, ...}`; duplicate slug returns 409 with `details.suggested_slug` for projects/envs/secrets.
- RQ-004 UI create flows for project/env/secret have Name (free-form, required) and Slug (auto-generated from name, lower-case, editable); slug/name validation hints; taken slugs show an available suggestion and apply server suggestions; slug rules keep existing project/env/secret patterns.
- RQ-005 UI displays display names with slugs in project/env/secret lists, headers, details and quick open, and lets editors edit secret metadata (display name, description, owner, tags); references/copy paths keep using slugs. Quick open searches both names and slugs without loading values.
- RQ-006 CLI/API compatibility: existing `ans` commands, `/v1/resolve`, refs, Argo registration, and legacy create request shapes remain working; new metadata is additive.
- RQ-007 Bump release metadata, chart/image defaults, plugin `ANS_VERSION`, test defaults and versioned docs/examples to `0.9.0` without tagging/pushing.
- RQ-008 Verify in Docker Compose from a clean dev store: legacy create/reveal/resolve works, new metadata/slug create works, duplicate slug returns suggestion, PATCH metadata persists, field edits preserve metadata, and UI assets build/serve.

## Acceptance Criteria

### AC-001 Storage and model compatibility
- Given existing 0.8.0 data, When the new backend starts, Then old projects/envs/secrets remain addressable by their existing keys as slugs, display names fall back to slugs, and schema/backup format is unchanged.
- Evidence: model/store/restore tests and Compose smoke with old-shaped data.

### AC-002 Metadata API and preservation
- Given an authorized editor, When they PATCH metadata, Then response and subsequent reads show it, audit records the metadata operation, and secret field PUT/copy preserve metadata; unauthorized callers fail closed.
- Evidence: Go API tests for project/env/secret metadata and secret updates.

### AC-003 Backward-compatible API and slug conflicts
- Given legacy create `{name}` or new `{slug,display_name}`, When it creates or conflicts, Then slugs are used in legacy fields, new responses include slug/display_name/metadata, duplicates return 409 with suggested_slug, and existing paths/refs still resolve.
- Evidence: Go API/client tests and resolve/copy tests.

### AC-004 UI slug generation and conflict suggestions
- Given create dialogs, When the user types a free-form name, Then slug is generated automatically until manually edited, invalid/taken slugs are explained, and applying a suggestion produces an available valid slug.
- Evidence: Vitest slug helper/dialog tests.

### AC-005 UI names, slugs and secret metadata
- Given lists/details/quick open, When rendering or searching, Then display names and slugs are visible and metadata can be edited by editors; copy paths/references still use slugs and no values leak.
- Evidence: Vitest component tests and UI build.

### AC-006 0.9.0 release metadata and Compose verification
- Given the repository and a Compose smoke run, When checks run, Then versions agree on 0.9.0 and the end-to-end Compose script passes.
- Evidence: version grep, repository checks, Compose smoke log.

## Assumptions

- Schema remains 4; new index metadata is additive optional JSON ignored by 0.8.0 readers (metadata may be dropped by old writers, values/slugs remain safe).
- Display names allow any Unicode text up to bounded length; slugs stay constrained by the existing per-level patterns and are never renamed by metadata PATCH.
- UI labels the field Name while JSON uses `display_name` to avoid changing legacy `name=slug` API fields.

## Edge Cases

- Empty/whitespace/newline/control names; non-Latin names with no transliteration; very long names; taken slugs with suffixes; server-only hidden slug conflict; metadata PATCH with omitted vs empty fields; old records missing metadata; copy into existing target preserving target metadata; rolling upgrade metadata loss while values stay intact.

## Open Questions

- none

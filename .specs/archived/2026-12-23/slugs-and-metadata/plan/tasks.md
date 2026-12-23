# Slugs and metadata Tasks

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/model/model.go` | T1.1 |
| `internal/api/` | T1.2, T1.3, T1.4 |
| `ui/src/` | T2.1–T2.4 |
| docs, release metadata, tests | T3.1–T3.3 |

## Implementation Context

- MVP Goal: stable slugs + additive metadata for project/env/secret, UI create slug generation/suggestions, metadata editing, 0.9.0 + Compose smoke.
- Acceptance Boundaries: AC-001..AC-006.
- Key Rules: no schema/bucket change; legacy fields/requests/refs stay compatible; metadata is value-free and authorization is enforced server-side; no slug renames; no tag/push.
- Proof Signals: model/API/UI tests, repo checks, version grep 0.9.0, Compose smoke log.

## Phase 1: Model and API

- [x] T1.1 Add optional metadata fields/validation helpers and fallback semantics to `Index`, `EnvMeta`, `SecretMeta`; add model tests. Touches: internal/model/model.go, internal/model/model_test.go
      Proof: test internal/model/model_test.go TestMetadataValidationAndFallback
- [x] T1.2 Add slug parsing/suggestion helpers and legacy/new create request handling for project/env/secret with 409 `suggested_slug`; update views with slug/display_name/metadata; add API tests. Touches: internal/api/projects.go, internal/api/secrets.go, internal/api/slugs.go, internal/api/projects_test.go if present, internal/api/api_test.go, internal/api/secret_create_test.go
      Proof: test internal/api/metadata_test.go TestLegacyCreatesAndSlugConflicts
- [x] T1.3 Add PATCH metadata handlers/routes for project/env/secret with permissions/audit and metadata preservation across field PUT/write/copy; add API tests. Touches: internal/api/metadata.go, internal/api/router.go, internal/api/secrets.go, internal/api/handlers.go, internal/api/metadata_test.go, internal/api/secret_copy_test.go
      Proof: test internal/api/metadata_test.go TestEntityMetadataAndSlugViews
- [x] T1.4 Update delete/project/env listing/secret detail tests and add compatibility tests for legacy records without metadata. Touches: internal/api/projects.go, internal/api/api_test.go, internal/api/secret_copy_test.go
      Proof: test internal/api/metadata_test.go TestMetadataAuthorization

## Phase 2: UI

- [x] T2.1 Add pure slug helpers (transliteration, validation, conflict suggestion for project/env/secret) and tests. Touches: ui/src/slug.ts, ui/src/slug.test.ts
      Proof: test ui/src/slug.test.ts generates transliterated slugs from free-form names
- [x] T2.2 Update UI API types/methods for slug/display_name/metadata, legacy/new create payloads and metadata PATCH; add API tests and 409 suggestion error mapping. Touches: ui/src/api.ts, ui/src/api.test.ts
      Proof: test ui/src/api.test.ts sends slug, display name and metadata on create
- [x] T2.3 Add reusable Name/Slug inputs with auto-generation and conflict suggestion plus create dialogs for project/env/secret; add tests. Touches: ui/src/hooks/useSlugDraft.ts, ui/src/components/SlugFields.tsx, ui/src/components/SlugFields.test.ts, ui/src/pages/Projects.tsx, ui/src/pages/Project.tsx, ui/src/pages/Environment.tsx, ui/src/pages/Project.test.ts if present, ui/src/pages/Projects.test.ts
      Proof: test ui/src/pages/Projects.test.ts auto-generates a slug and applies the conflict suggestion
- [x] T2.4 Show display names + slugs in lists/sidebar/headers/quick open and add secret metadata edit dialog/display; preserve slug references/copy paths; add tests. Touches: ui/src/components/SecretDetail.tsx, ui/src/components/SecretDetail.test.ts, ui/src/components/SecretMetadataDialog.tsx, ui/src/components/SecretMetadataDialog.test.ts, ui/src/components/Layout.tsx, ui/src/components/Layout.test.ts, ui/src/components/QuickOpen.tsx, ui/src/components/QuickOpen.test.ts, ui/src/pages/Project.tsx, ui/src/pages/Environment.tsx, ui/src/format.ts if needed
      Proof: test ui/src/components/SecretMetadataDialog.test.ts saves name, description, owner and tags

## Phase 3: Verification, docs and 0.9.0

- [x] T3.1 Update docs/contexts/changelogs and 0.9.0 version metadata (chart/values/plugin/tests/examples). Touches: docs/ui.md, docs/runbook.md, README.md, deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, test/helm/plugin-token-bootstrap.sh, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, docs/argo.md, docs/quickstart.md, docs/raft.md, docs/release.md, examples/gitlab-ci/*, module context/changelogs, .speckeep/changelog/
      Proof: docs docs/ui.md
- [x] T3.2 Add Compose smoke script and run it against a fresh dev store; record API/UI compatibility evidence. Touches: test/compose-slugs-metadata-smoke.sh, .specs/active/slugs-and-metadata/proof-compose.log
      Proof: manual .specs/active/slugs-and-metadata/proof-compose.log
- [x] T3.3 Run full repo checks and record proof log. Touches: .specs/active/slugs-and-metadata/proof-checks.log
      Proof: manual .specs/active/slugs-and-metadata/proof-checks.log

## Acceptance Coverage

- AC-001 -> T1.1, T1.4, T3.2
- AC-002 -> T1.3, T1.4, T2.2, T2.4
- AC-003 -> T1.2, T2.2, T3.2
- AC-004 -> T2.1, T2.3
- AC-005 -> T2.4, T3.2
- AC-006 -> T3.1, T3.2, T3.3

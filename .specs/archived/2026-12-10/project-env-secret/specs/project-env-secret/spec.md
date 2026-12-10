# Project → environment → secret hierarchy

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, internal/api/module-context/context.md, internal/resolve/module-context/context.md, ui/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: a first-class environment between project and secret, `project/env/secret#field` references, project/env/secret bindings, schema 4, and every client surface.
- Out of scope: product/workspace, per-env keys/backups, env-scoped admin, default env, env rename, two-segment compatibility.

## Goal

A project such as `main-project` holds `dev`, `test` and `prod` environments with independent secrets, while one `main-project` binding grants every environment. Clean break: no production data, schema 3 is rejected, not migrated.

## Scope

- Project → env → secret → field; env is a full entity under a project.
- Three-segment references and project+env annotations; no two-segment form.
- Bindings: `project`, `project/env`, `project/env/secret`.
- Schema 4 store, AAD, refindex, audit, refresh, backup/restore.
- API, CLI, UI, CMP plugin, Helm chart, docs, e2e; release 0.6.0.

## Requirements

- RQ-001 Project contains envs; env unique per project, secret unique per env, project names global. Env create/delete/list; delete only when empty.
- RQ-002 Secrets/fields live under `project/env`; schema 4 carries env in index, secret document and secret AAD; schema 3 is rejected.
- RQ-003 Grammar is `<project>/<env>/<secret>#<field>`; bare `ans:` uses the same path; short form requires both project and env annotations.
- RQ-004 Bindings support `project`, `project/env`, `project/env/secret`; strongest wins; a project binding covers all envs.
- RQ-005 API, resolve/refs, audit, refresh lookup and app refs include env.
- RQ-006 CLI manages envs, accepts `project/env/secret#field`, and creates project/env/secret bindings.
- RQ-007 UI groups secrets by env, routes per env, and exposes project/env/secret bindings with suggestions.
- RQ-008 Backup/restore uses schema 4 and carries envs; one backup covers all envs; restore rejects schema 3.
- RQ-009 CMP plugin and Helm chart support env-scoped plugin bindings; docs/examples/e2e use three-segment refs; release 0.6.0.
- RQ-010 Errors name the missing/invalid segment; empty-env delete, duplicate env/secret and unknown env are rejected.
- RQ-011 The UI presents a project-level environment overview and a separate environment workspace; environment create/delete is not mixed into the secret header.
- RQ-012 The sidebar renders the project → environment hierarchy from one visible-summary listing; the active project is expanded and every env row links to its workspace.

## Non-Goals

- Per-env keysets, S3 destinations, retention or restore.
- Env rename, env-scoped admin roles, quotas.
- Default environment or backward-compatible two-segment references.
- Product/workspace grouping.

## Acceptance Criteria

### AC-001 Environment lifecycle

- Why: environments are the new unit of organization.
- **Given** project `main-project`, **When** the admin creates `dev` and `test`, **Then** both list under `main-project` and `database` may exist in each.
- Evidence: API/CLI/UI show envs; duplicate env and deleting a non-empty env fail.

### AC-002 Reference grammar

- Why: manifests and the CMP must address the right environment.
- **Given** a secret in `main-project/dev`, **When** a manifest uses `<ans:main-project/dev/database#password>`, **Then** it resolves; `<ans:main-project/database#password>` and a short token without env fail.
- Evidence: resolver/plugin tests and an Argo render.

### AC-003 Access boundaries

- Why: one project grant must cover all envs, while env grants can be narrower.
- **Given** identities bound to `main-project`, `main-project/dev` and `main-project/dev/database`, **When** each reads, **Then** the first sees all envs, the second only dev, the third only that secret.
- Evidence: authz matrix tests and API 403/200.

### AC-004 Schema 4 durability

- Why: every stored byte and backup must carry the environment.
- **Given** secrets in two envs, **When** a backup is exported and restored, **Then** both envs and their values return; a schema-3 document is rejected.
- Evidence: backup/restore and AAD tests.

### AC-005 Surfaces and release

- Why: the change is only useful if every client follows it.
- **Given** the 0.6.0 tree, **When** Go/UI/chart/e2e checks run, **Then** API, CLI, UI, plugin and docs use three-segment refs and all gates pass.
- Evidence: test suites, helm render/e2e, version gate, docs review.

### AC-006 Environment navigation

- Why: an environment is a first-class level; the project page must not mix environment navigation, metadata and secret editing.
- **Given** project `main-project` with `dev` and `test`, **When** an operator opens `/projects/main-project`, **Then** the page lists both environments with their metadata and actions; opening `dev` moves to `/projects/main-project/envs/dev` with its secrets, and environment create/delete happens only from the overview.
- Evidence: UI navigation tests, production build and `docs/ui.md`.

### AC-007 Sidebar hierarchy

- Why: the sidebar should show the same hierarchy the rest of the UI uses, without N+1 project-detail requests.
- **Given** visible projects with environments, **When** the sidebar loads, **Then** each project row can expand into its visible environments with per-env secret counts; the active project is expanded, other projects stay collapsed, and env rows navigate to `/projects/{project}/envs/{env}`.
- Evidence: `GET /v1/projects` env-summary tests and `ui/src/components/Layout.test.ts`.

## Assumptions

- No production data; test data may be wiped.
- One keyset and one backup; env does not change ownership of either.
- Admin and `default_viewer` remain global.
- Env rename is deferred; envs are immutable after creation.
- One Argo CD instance and one repo-server plugin token per install.

## Open Questions

none — clean break, full env entity, env bindings and one backup were confirmed.

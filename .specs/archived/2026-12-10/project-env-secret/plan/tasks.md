# Project → environment → secret hierarchy Tasks

## Phase Contract

Inputs: `spec.md`; module contexts for model, store, raft, api, resolve, ui, helm, test.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: a task cannot be mapped to an AC or a surface.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/model/model.go | T1.1, T1.3 |
| internal/crypto/crypto.go | T1.2 |
| internal/store/{store.go,storetest} | T1.3 |
| internal/store/bbolt | T1.4 |
| internal/store/raft | T1.5 |
| internal/store/refindex, backupdoc | T1.6 |
| internal/audit | T1.7 |
| internal/refresh | T1.8 |
| internal/backup, internal/restore | T1.9 |
| internal/resolve | T2.1, T2.2, T2.3 |
| cmd/ans/generate.go | T2.4 |
| internal/api | T3.1, T3.2, T3.6 |
| internal/authz | T3.2 |
| internal/client | T3.3, T3.6 |
| cmd/ans | T3.4 |
| ui/src | T4.1, T4.2, T4.3, T4.4, T4.6, T4.7, T4.8 |
| deploy/helm | T5.1 |
| docs/, README.md | T5.2 |
| test/ | T5.3 |
| module-context/changelog | T5.4 |
| all | T6.1, T6.2 |

## Implementation Context

- MVP Goal: schema 4 + three-segment refs + env bindings, working from CLI/API against a fresh store.
- Acceptance Boundaries: AC-001..AC-005.
- Key Rules: clean break; no schema-3 reader, no two-segment refs, no default env; one keyset and one backup.
- Data/Domain Invariants: project names global; env unique per project; secret unique per env; env deletion only when empty; env immutable.
- Contracts: `project/env/secret#field`; bindings `project`, `project/env`, `project/env/secret`; API paths include env; audit/refindex/refresh carry env.
- Proof Signals: Go/UI/chart/e2e tests, a fresh schema-4 store, backup/restore with two envs, resolver failures for old refs.
- Out of Scope: product/workspace, per-env keys/backups, env rename, env-scoped admin.

## Phase 1: Schema 4 foundation

Goal: make every persisted byte and reference index carry the environment before API/UI work.

- [x] T1.1 Introduce schema 4 model types: env metadata in the index, env in `SecretDocument`, env validation, env-aware AAD and caps. Touches: internal/model/model.go, internal/model/model_test.go
      Proof: test internal/model/model_test.go
- [x] T1.2 Update crypto to encrypt/decrypt env-scoped documents and reject schema 3. Touches: internal/crypto/crypto.go, internal/crypto/crypto_test.go
      Proof: test internal/crypto/crypto_test.go
- [x] T1.3 Update store contracts and test backend for env-aware project readers, refs and app refs. Touches: internal/store/store.go, internal/store/storetest/
      Proof: code internal/store/store.go
- [x] T1.4 Update bbolt schema 4, env index/secrets, export/import. Touches: internal/store/bbolt/
      Proof: test internal/store/bbolt/export_test.go
- [x] T1.5 Update Raft FSM, project/env commands, snapshots and audit for schema 4. Touches: internal/store/raft/
      Proof: test internal/store/raft/fsm_test.go
- [x] T1.6 Update refindex and backup document keys/schema for env. Touches: internal/store/refindex/, internal/store/backupdoc/
      Proof: test internal/store/backupdoc/stream_test.go
- [x] T1.7 Add env to audit events and filters. Touches: internal/audit/
      Proof: code internal/audit/audit.go
- [x] T1.8 Add env to refresh changes, app refs, coordinator and audit. Touches: internal/refresh/
      Proof: test internal/refresh/refresh_test.go
- [x] T1.9 Update backup/restore for schema 4 and reject schema 3. Touches: internal/backup/, internal/restore/, internal/restore/restore_test.go
      Proof: test test/restore/restore_test.go

## Phase 2: Grammar and CMP

Goal: parse and resolve three-segment references, including annotations and app registration.

- [x] T2.1 Parse `project/env/secret#field`, add `Ref.Env`, validation and errors. Touches: internal/resolve/parse.go, internal/resolve/parse_test.go
      Proof: test internal/resolve/parse_test.go
- [x] T2.2 Require project+env annotations for the short form; update annotation tests. Touches: internal/resolve/annotations.go, internal/resolve/annotations_test.go
      Proof: test internal/resolve/annotations_test.go
- [x] T2.3 Update batch resolution, ref keys and client resolve types for env. Touches: internal/resolve/resolve.go, internal/resolve/resolve_test.go, internal/client/client.go
      Proof: test internal/resolve/resolve_test.go
- [x] T2.4 Register env-scoped refs from `ans generate` and values. Touches: cmd/ans/generate.go, cmd/ans/generate_test.go
      Proof: test cmd/ans/generate_test.go

## Phase 3: API, authz and CLI

Goal: expose env CRUD, env-scoped secret/field routes and env bindings.

- [x] T3.1 Add env routes and handlers; update project/secret/field/reveal/resolve/ref registration for env. Touches: internal/api/router.go, internal/api/projects.go, internal/api/secrets.go, internal/api/handlers.go, internal/api/validation.go, internal/api/applications.go, internal/api/changes.go
      Proof: code internal/api/router.go
- [x] T3.2 Add `project/env` and `project/env/secret` bindings to authz and API authorization. Touches: internal/authz/, internal/api/authorize.go
      Proof: test internal/authz/authz_test.go
- [x] T3.3 Add env-aware client methods and DTOs. Touches: internal/client/
      Proof: code internal/client/client.go
- [x] T3.4 Add CLI env commands, composite refs and env token bindings. Touches: cmd/ans/main.go, cmd/ans/projects.go, cmd/ans/set.go, cmd/ans/get.go, cmd/ans/delete.go, cmd/ans/token.go
      Proof: code cmd/ans/projects.go
- [x] T3.5 Add API/authz/CLI tests for env lifecycle, refs and 403/200 boundaries. Touches: internal/api/*_test.go, internal/authz/*_test.go, cmd/ans/*_test.go
      Proof: test internal/api/api_test.go
- [x] T3.6 Add visible env names and per-env secret counts to `GET /v1/projects` and the Go client, filtered by the same rules as project detail. Touches: internal/api/projects.go, internal/api/api_test.go, internal/api/authorize_test.go, internal/client/client.go
      Proof: test internal/api/authorize_test.go

## Phase 4: UI

Goal: let a person navigate project → env → secret and bind identities to envs.

- [x] T4.1 Add env types/routes and env-aware secret detail/form in the client and router. Touches: ui/src/api.ts, ui/src/App.tsx, ui/src/components/SecretDetail.tsx, ui/src/components/SecretForm.tsx
      Proof: code ui/src/api.ts
- [x] T4.2 Add env tabs/sections, env create/delete and env-scoped secret list/search. Touches: ui/src/pages/Project.tsx, ui/src/components/
      Proof: code ui/src/pages/Project.tsx
- [x] T4.3 Add project/env/secret binding scopes and suggestions to Access. Touches: ui/src/pages/Access.tsx
      Proof: code ui/src/pages/Access.tsx
- [x] T4.4 Add env to audit filters/events and env counts to Projects. Touches: ui/src/pages/Audit.tsx, ui/src/pages/Projects.tsx, ui/src/api.ts
      Proof: code ui/src/pages/Audit.tsx
- [x] T4.5 Add UI tests and run the production build. Touches: ui/src/**/*.test.ts, ui/src/jsonTree.test.ts
      Proof: test ui/src/api.test.ts
- [x] T4.6 Split the project workspace into a project-level environment overview and a separate environment workspace; move environment create/delete out of the secret header. Touches: ui/src/pages/Project.tsx, ui/src/pages/Environment.tsx, ui/src/App.tsx, ui/src/components/Layout.tsx
      Proof: code ui/src/pages/Environment.tsx
- [x] T4.7 Cover environment overview/workspace navigation with UI tests and update the UI contract docs. Touches: ui/src/pages/EnvironmentFlow.test.ts, docs/ui.md, ui/module-context/context.md
      Proof: test ui/src/pages/EnvironmentFlow.test.ts
- [x] T4.8 Render the project → env hierarchy in the sidebar, auto-expand the active project and add UI coverage. Touches: ui/src/components/Layout.tsx, ui/src/components/Layout.test.ts, ui/src/api.ts
      Proof: test ui/src/components/Layout.test.ts

## Phase 5: Helm, docs and e2e

Goal: make the release shippable and documented.

- [x] T5.1 Support env-scoped plugin token bindings and 0.6.0 chart metadata/notes. Touches: deploy/helm/templates/plugin-token-bootstrap.yaml, deploy/helm/values.yaml, deploy/helm/Chart.yaml, deploy/plugin/versions.env
      Proof: code deploy/helm/templates/plugin-token-bootstrap.yaml
- [x] T5.2 Rewrite grammar, annotations, bindings, API, CLI, UI and runbook docs/examples. Touches: docs/argo.md, docs/auth.md, docs/ui.md, docs/runbook.md, docs/raft.md, docs/release.md, README.md
      Proof: docs README.md
- [x] T5.3 Update e2e demo/scripts and chart tests to three-segment refs and env bindings. Touches: test/e2e-kind/, test/helm/
      Proof: code test/e2e-kind/run.sh
- [x] T5.4 Update module contexts and changelogs for the new hierarchy. Touches: internal/**/module-context/, ui/module-context/, deploy/helm/module-context/, test/module-context/, .speckeep/changelog/
      Proof: docs internal/api/module-context/changelog/2026-12-10-114500-project-env-secret.md
- [x] T5.5 Fix the local dev Compose startup after the schema break: create a missing key on first start, add `make dev-reset`, and document it. Touches: deploy/compose/docker-compose.yml, Makefile, README.md, docs/runbook.md, .gitignore
      Proof: code deploy/compose/docker-compose.yml

## Phase 6: Validation and close

Goal: prove a fresh schema-4 install works end to end and leave a reviewable package.

- [x] T6.1 Run Go/UI/chart/e2e checks and fix regressions. Touches: internal/, ui/, deploy/helm/, test/
      Proof: command exit=0 go test -race ./...
- [x] T6.2 Validate a fresh schema-4 store: project/envs/secrets, resolve, bindings, backup/restore; capture evidence. Touches: .specs/active/project-env-secret/evidence.md
      Proof: manual .specs/active/project-env-secret/evidence.md
- [x] T6.3 Align spec/tasks/changelogs with what shipped and run `speckeep check`. Touches: .specs/active/project-env-secret/spec.md, .specs/active/project-env-secret/tasks.md
      Proof: manual .specs/active/project-env-secret/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.3, T1.4, T1.5, T3.1, T3.4, T4.2, T6.1
- AC-002 -> T2.1, T2.2, T2.3, T2.4, T3.1, T3.3, T5.2, T5.3, T6.1
- AC-003 -> T1.3, T1.7, T1.8, T3.2, T3.4, T4.3, T6.1
- AC-004 -> T1.1, T1.2, T1.4, T1.5, T1.6, T1.9, T6.1
- AC-005 -> T3.1, T3.3, T3.4, T4.1, T4.2, T4.3, T4.4, T5.1, T5.2, T5.3, T6.1
- AC-006 -> T4.6, T4.7
- AC-007 -> T3.6, T4.8

# Anchor Safe: Project → Secret → Field Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/*`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: an AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `CONSTITUTION.md`, `.speckeep/constitution.summary.md` | T1.1 |
| `internal/model` | T1.2 |
| `internal/store`, `internal/store/{bbolt,raft}` | T1.3 |
| `internal/authz` | T1.4 |
| `internal/api` | T2.1, T2.2, T2.3 |
| `internal/client` | T2.4 |
| `internal/resolve`, `test/filter/testdata` | T2.5, T4.1 |
| `cmd/ans` | T2.6 |
| `ui/src` | T3.1, T3.2, T3.3, T3.4, T3.5, T3.6 |
| `docs`, `examples/cli`, `deploy/helm` | T4.1, T4.2 |
| `test/leak`, `test/restore`, `test/raft`, `test/e2e-kind` | T4.3 |
| `REPOSITORY_MAP.md`, `*/CONTEXT.md` | T4.4 |

## Implementation Context

- MVP Goal: schema 2, project/secret ACL, project/secret/field API, client, CLI and resolver; the UI follows.
- Acceptance Boundaries: `AC-001`..`AC-011` backend/CLI, `AC-012`..`AC-015` UI, `AC-016`..`AC-018` hard break/docs/audit.
- Key Rules: hard break; no schema-1 reader and no `/fields` routes; one encrypted document per project with nested secrets; scope strings `project` and `project/secret`; roles additive `max`; project create/delete admin-only.
- Data Invariants: `Document.Schema=2`; document and secret revisions advance once per write; values are non-empty strings; 64 KiB per value, 1 MiB per document; names reject `/` and `#`.
- Contracts: `contracts/api.md` (routes, filtering, `if_revision`), `contracts/resolver.md` (`ans:project/secret#field`, `<secret#field>`), `contracts/events.md` (no values in audit).
- Proof Signals: `go test -race`, filter/leak/restore/raft suites, UI Vitest + Playwright checklist, compose/Docker smoke, audit lines.
- Out of Scope: per-field ACL, data migration, project/secret rename, history, OIDC, encryption/key-custody changes.

## Phase 1: Foundation

Goal: lock the constitution and build the schema, store and authorization primitives every later phase depends on.

- [x] T1.1 Amend the constitution to 1.4.0 (hierarchy, secret scopes, new grammar, hard break) and refresh the summary. Touches: CONSTITUTION.md, .speckeep/constitution.summary.md
      Proof: docs CONSTITUTION.md
      Proof: docs .speckeep/constitution.summary.md
- [x] T1.2 Implement schema 2 in `model`: `Document`, `Secret`, `FieldEntry`, revisions, secret/field validation and `ErrSchemaUnsupported`. Touches: internal/model, internal/crypto/crypto_test.go
      Proof: code internal/model/model.go
      Proof: test internal/model/model_test.go TestDocumentRoundTripAndValidate
- [x] T1.3 Add `Store.DeleteProject` and the `delete_project` FSM command across storetest, bbolt and Raft; cover conflict/not-found and snapshots. Touches: internal/store, test/raft
      Proof: code internal/store/store.go
      Proof: test internal/store/raft/fsm_test.go TestDeleteProject
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory
- [x] T1.4 Implement scope-aware authorization: `project` and `project/secret` parsing, effective `max` role, binding validation, `CanViewSecret`/`CanEditSecret`, admin bypass. Touches: internal/authz
      Proof: code internal/authz/authz.go
      Proof: test internal/authz/authz_test.go TestSecretScopes

## Phase 2: Backend and CLI

Goal: deliver the complete non-UI path from project creation to resolution.

- [x] T2.1 Implement project handlers and routes: admin create/delete, filtered list/detail with secret metadata and no values, `secret_count`, audit. Touches: internal/api
      Proof: code internal/api/projects.go
      Proof: test internal/api/api_test.go TestProjectAndSecretLifecycle
- [x] T2.2 Implement secret handlers: create, reveal (`reveal_secret`), atomic replace with `if_revision`, delete, revision advancement and validation. Touches: internal/api
      Proof: code internal/api/secrets.go
      Proof: test internal/api/api_test.go TestSecretAtomicReplace
- [x] T2.3 Implement field routes, resolve refs `{project,secret,field}`, all-or-nothing 403/404, `schema_unsupported`, old `/fields` 404 and the expanded role matrix. Touches: internal/api, internal/audit
      Proof: code internal/api/handlers.go
      Proof: test internal/api/matrix_test.go TestEndpointRoleMatrix
      Proof: test internal/api/api_test.go TestSchemaOneIsRejected
- [x] T2.4 Extend the typed client: project/secret/field methods, `Secret`/`Project` DTOs, resolve refs, scoped identities. Touches: internal/client
      Proof: code internal/client/client.go
      Proof: test internal/client/client_test.go TestSecretAndProjectMethods
- [x] T2.5 Replace the resolver grammar: canonical `<ans:project/secret#field>` with a bare `ans:` inline alias, annotation `<secret#field>`, malformed-token failure, operation/escape behavior and filter goldens. Touches: internal/resolve, test/filter
      Proof: code internal/resolve/parse.go
      Proof: test internal/resolve/parse_test.go TestScanRejectsMalformed
      Proof: test test/filter/golden_test.go TestGolden
- [x] T2.6 Update the CLI: composite refs for set/get/delete, `projects`, `secrets`, `fields`, `project create|delete`, `secret create|delete`, token `--secret` bindings. Touches: cmd/ans
      Proof: code cmd/ans/main.go
      Proof: test cmd/ans/cli_test.go TestCLISecretReferences
- [x] T2.7 Prove the backend MVP end to end against a fresh store: project/secret create, secret-only viewer, resolve success/403, old syntax and schema-1 rejection. Touches: test/e2e-kind, test/leak, test/restore, Makefile
      Proof: chore Makefile
      Proof: chore test/e2e-kind/run.sh
      Proof: test test/restore/restore_test.go TestRestoreDrill
      Proof: test internal/api/matrix_test.go TestEndpointRoleMatrix
      Proof: test internal/resolve/parse_test.go TestScanRejectsMalformed

## Phase 3: Web UI

Goal: make secrets the UI unit: list, edit as fields or JSON, reveal the whole secret, manage scopes.

- [x] T3.1 Update the UI client and permissions: new DTOs/methods, `roleFor(project,secret)`, create-project/secret capabilities, routes `/projects/:p/secrets/:s`. Touches: ui/src/api.ts, ui/src/permissions.ts, ui/src/App.tsx, ui/src/permissions.test.ts, ui/src/api.test.ts
      Proof: code ui/src/api.ts
      Proof: code ui/src/permissions.ts
      Proof: test ui/src/permissions.test.ts
- [x] T3.2 Build the Projects screen: admin New project, filtered list with secret count, loading/empty/error states. Touches: ui/src/pages/Projects.tsx
      Proof: code ui/src/pages/Projects.tsx
      Proof: docs docs/ui.md
- [x] T3.3 Build the Project screen: secret rows with field names/count, New secret for project editors, navigation, states. Touches: ui/src/pages/Project.tsx
      Proof: code ui/src/pages/Project.tsx
- [x] T3.4 Build the Secret screen: masked fields, one Reveal, Fields/JSON toggle with import/export, atomic save with `if_revision`, conflict/validation errors, delete confirmation. Touches: ui/src/pages/Secret.tsx, ui/src/components/SecretForm.tsx, ui/src/components/JsonEditor.tsx, ui/src/json.ts, ui/src/components/FieldForm.tsx, ui/src/components/SecretField.tsx
      Proof: code ui/src/pages/Secret.tsx
      Proof: code ui/src/components/SecretForm.tsx
      Proof: test ui/src/json.test.ts
- [x] T3.5 Build the Access screen scopes: project/secret binding rows, create/update identity, one-time token, revoke, admin guard. Touches: ui/src/pages/Access.tsx
      Proof: code ui/src/pages/Access.tsx
- [x] T3.6 Add UI tests and run the browser checklist: Vitest for JSON/permissions/errors, Playwright for projects, secret reveal/edit, Access, storage/network assertions; record evidence. Touches: ui/src/api.test.ts, ui/src/permissions.test.ts, ui/src/json.test.ts, docs/ui.md, docs/ui
      Proof: test ui/src/api.test.ts
      Proof: test ui/src/json.test.ts
      Proof: docs docs/ui.md
      Proof: docs docs/ui/secret-viewer.png

## Phase 4: Hard Break and Validation

Goal: leave the feature documented, reproducible and proven.

- [x] T4.1 Update Argo/Helm/filter docs and examples: `project/secret#field`, `<secret#field>`, CMP/plugin image, `examples/cli` rewrite. Touches: docs/argo.md, deploy/helm, examples/cli, test/filter
      Proof: docs docs/argo.md
      Proof: docs examples/cli/README.md
      Proof: test test/filter/golden_test.go TestGolden
      Proof: code deploy/helm/templates/NOTES.txt
- [x] T4.2 Document the hard break: runbook reset/backup, auth scopes, README quickstart, old-route/schema errors and manifest migration. Touches: docs/runbook.md, docs/auth.md, README.md
      Proof: docs README.md
      Proof: docs docs/runbook.md
      Proof: docs docs/auth.md
      Proof: test internal/api/api_test.go TestSchemaOneIsRejected
      Proof: test internal/resolve/parse_test.go TestScanRejectsMalformed
- [x] T4.3 Run the full regression: Go race suite, filter/leak/restore/raft, UI tests, Docker/compose smoke, schema-1 and secret-only checks. Touches: Makefile, test/e2e-kind/run.sh
      Proof: chore Makefile
      Proof: chore test/e2e-kind/run.sh
      Proof: test test/leak/leak_test.go TestMarkerNeverReachesDiskLogsOrAudit
      Proof: test test/restore/restore_test.go TestRestoreDrill
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory
- [x] T4.4 Refresh module context and the repository map for the new routes, commands and UI screens. Touches: REPOSITORY_MAP.md, internal/CONTEXT.md, cmd/CONTEXT.md, ui/CONTEXT.md
      Proof: docs REPOSITORY_MAP.md
      Proof: docs internal/CONTEXT.md
      Proof: docs cmd/CONTEXT.md
      Proof: docs ui/CONTEXT.md
      Proof: docs internal/store/raft/CONTEXT.md

## Acceptance Coverage

- AC-001 -> T1.2, T2.2, T3.4, T4.3
- AC-002 -> T2.5
- AC-003 -> T2.5, T4.1
- AC-004 -> T2.1, T4.3
- AC-005 -> T2.2
- AC-006 -> T2.1
- AC-007 -> T2.2, T3.4
- AC-008 -> T2.2, T3.4
- AC-009 -> T2.4, T2.6
- AC-010 -> T1.4, T2.1, T2.2, T3.5
- AC-011 -> T2.3
- AC-012 -> T3.2
- AC-013 -> T3.4, T3.6
- AC-014 -> T3.5, T3.6
- AC-015 -> T3.4, T3.6
- AC-016 -> T2.3, T2.6, T4.2
- AC-017 -> T2.5, T4.1
- AC-018 -> T2.1, T2.2, T2.3, T4.3

## Notes

- No task may keep a schema-1 fallback or a `#` alias; the break is intentional.
- The UI never renders a value outside the text-node path and never stores one.
- `if_revision` is mandatory for existing-secret replaces; a 409 must be recoverable in the UI.
- Audit assertions must check field names and the absence of values, not only the operation.

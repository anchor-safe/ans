# Anchor Safe: Project → Secret → Field Plan

## Phase Contract

Inputs: `spec.md`, constitution, current `model`/`store`/`authz`/`api`/`resolve`/UI surfaces.
Outputs: `plan.md`, `data-model.md`, `contracts/api.md`, `contracts/resolver.md`, `contracts/events.md`.
Stop if: a decision would need a new requirement outside the spec — not the case.

## Goal

Replace the project→field document with a schema-2 document that holds named secrets, each with fields and its own revision. Authorization gains a secret scope (`project/secret`) on top of the project scope, project reads become filtered metadata, the resolver uses `<ans:<project>/<secret>#<field>>` (with a bare `ans:` inline alias), and the UI edits and reveals a secret as one object. Storage keys, AAD and Raft log encryption stay project-level; the break is limited to the document shape and the API/grammar contracts.

## MVP Slice

- Schema 2, secret/project CRUD, filtered reads, secret-scoped authz, resolve, CLI and resolver grammar: `AC-001`..`AC-011`, plus `AC-018`.
- UI projects/secrets/Access, JSON/fields editor and whole-secret reveal: `AC-012`..`AC-015`.
- Hard-break docs, Argo/filter updates and constitution: `AC-016`, `AC-017`.

## First Validation Path

```bash
export ANS_TOKEN=dev-token-0123456789
go run ./cmd/ans-backend --listen 127.0.0.1:18081 --data-dir /tmp/ans-scopes &
./bin/ans project create payments && ./bin/ans secret create payments/database
./bin/ans set payments/database#password --value s3cr3t
printf 'password: ans:payments/database#password\n' | ./bin/ans resolve
# a token bound only to payments/database must get 403 on a sibling
```

## Scope

- `internal/{model,store,authz,api,client,resolve}`, `cmd/ans`, `test/filter`, `ui/src`.
- `docs/`, `examples/cli`, Helm/Argo examples, `CONSTITUTION.md`.
- Untouched: encryption/key custody, Raft topology, TLS, identity token hashing, Helm deployment shape.

## Performance Budget

- 20-reference resolve under 1 s locally (`SC-001`); project detail and secret reveal under 100 ms locally.
- UI reveal of a 50-field secret under 500 ms (`SC-003`); no new server-side cache.
- Existing limits remain: 64 KiB per value, 1 MiB per project document; project listing may decrypt one document per visible project.

## Implementation Surfaces

- `internal/model` — schema 2 `Document`/`Secret`, `ErrSchemaUnsupported`, validation, revisions; `internal/store` — `DeleteProject`, `bbolt` delete, `raft` command.
- `internal/authz` — scope parsing, `CanViewSecret`/`CanEditSecret`, effective role, binding validation.
- `internal/api` — project/secret/field routes, filtering, atomic PUT, resolve refs, audit; `internal/client` — types and methods.
- `internal/resolve` — grammar, generic tokens, malformed-`ans:` failure; `cmd/ans` — composite refs and project/secret commands.
- `ui/src` — routes, permissions, API client, Projects/Project/Secret/Access screens, `SecretForm`/`JsonEditor`.
- `docs/{argo,auth,runbook}.md`, `README.md`, `examples/cli/*`, `test/filter/testdata`, `CONSTITUTION.md`.

## Bootstrapping Surfaces

- none: all packages, the UI embed and the Raft FSM already exist; this feature extends them.

## Architecture Impact

- Storage format breaks (schema 2); old records are rejected, not migrated.
- Identity snapshot shape is unchanged; scope semantics change and are validated centrally.
- API/grammar break in `/v1`; CLI, UI, filter and Argo move together. Project deletion adds an FSM command; snapshots need no new state.
- Constitution 1.3.0 is amended to 1.4.0 for hierarchy and secret scopes before code lands.

## Acceptance Approach

- AC-001 -> model/document tests + schema rejection; prove with `go test ./internal/model ./internal/store/...` and an API schema error.
- AC-002 -> parser tests + CLI resolve; prove wrapped and inline forms, old `ans:project#field` errors and ops apply.
- AC-003 -> annotations + `test/filter` goldens; prove annotated doc only.
- AC-004 -> project handlers + API matrix; prove 201/403/409/204 and audit.
- AC-005 -> secret create/delete handlers; prove empty secret, 409, 403.
- AC-006 -> three-role API test; assert no values in project JSON.
- AC-007 -> secret GET + audit test; one `reveal_secret`, field names only.
- AC-008 -> secret PUT with `if_revision`; prove atomic replace, empty clear, stale 409.
- AC-009 -> CLI tests against a stub backend; prove set/get/delete/lists and usage errors.
- AC-010 -> `authz` unit/contract tests + matrix; prove additive roles and `/v1/me`.
- AC-011 -> resolve handler tests; prove 403 forbidden list and no partial values.
- AC-012 -> Projects screen + Playwright; prove admin create, scoped list, states.
- AC-013 -> Secret screen + Playwright; prove masked, one reveal, Fields/JSON, validation, conflict.
- AC-014 -> Access screen + Playwright; prove project/secret scopes, one-time token, revoke.
- AC-015 -> Playwright storage/network assertions; prove no values in list payload/storage/URL.
- AC-016 -> 404 route test, schema test, CLI error test, runbook section.
- AC-017 -> `go test ./test/filter/...` + docs diff; prove all examples use the new grammar.
- AC-018 -> audit tests for every op; assert no value fields in events.

## Data and Contracts

- `data-model.md`: `DM-001` project document, `DM-002` secret, `DM-003` field, `DM-004` identity binding scope.
- `contracts/api.md`: project/secret/field endpoints, filtering, `if_revision`, resolve, errors.
- `contracts/resolver.md`: `ans:project/secret#field`, `<secret#field>`, malformed-`ans:` failure.
- `contracts/events.md`: `project_*`, `secret_*`, `reveal_secret`, `write_secret`, field and resolve events; no values.
- AAD, key custody and Raft log format are unchanged; only the plaintext schema and API/grammar change.

## Implementation Strategy

- DEC-001 Keep one encrypted document per project with nested secrets
  Why: preserves AAD, key custody, Raft record size and the single CAS boundary; per-secret documents would multiply encryption and forwarding.
  Tradeoff: every write re-encrypts the project and serializes within it; large projects are bounded by the 1 MiB limit.
  Affects: `internal/model`, `internal/api`, `internal/store/*`; a secret also carries its own revision while CAS/AAD stay document-level; validation: AC-001, AC-008.

- DEC-002 Hard break to schema 2 with no schema-1 reader or migration
  Why: the user chose a clean model; a dual reader would keep field-shaped branches in every handler and the UI.
  Tradeoff: existing stores are unusable and must be recreated; operators need a backup and a documented reset. The `/v1` prefix stays because the product is pre-release.
  Affects: `internal/model`, `internal/api`, `docs/runbook.md`, compose data; validation: AC-016, `schema_unsupported` test.

- DEC-003 Encode scopes as `project` and `project/secret` keys in the existing bindings map
  Why: the identity snapshot shape and token hashing stay stable; a typed nested ACL would force schema v3 and a migration.
  Tradeoff: scope parsing moves into `authz`; no deny role and no per-field scope.
  Affects: `internal/authz`, `internal/api/identities.go`, `internal/client/identity.go`, UI permissions; validation: AC-010, authz contract tests.

- DEC-004 Filter project reads on the server; values only through a secret reveal
  Why: with secret bindings, returning all values in a project response would leak siblings.
  Tradeoff: the project list decrypts one document per project to compute visible secret counts; an extra request is needed to reveal. Every filtered read and secret write emits a secret-level audit event without values.
  Affects: `internal/api/handlers.go`, `internal/authz`, UI project/secret screens; validation: AC-006, AC-007, AC-015, AC-018.

- DEC-005 Add an atomic `PUT secret` with `if_revision`; keep field endpoints for CLI/automation
  Why: JSON import and field rows must save in one revision without partial writes; the CLI still needs a single-field set.
  Tradeoff: two write paths and revision handling; the UI must send the secret revision it loaded.
  Affects: `internal/api/secrets.go`, `internal/client`, `cmd/ans`, UI secret form; validation: AC-008, AC-009.

- DEC-007 Remove the old grammar and `/fields` routes with no aliases
  Why: hard break keeps the parser and router unambiguous and forces stale manifests to fail.
  Tradeoff: every CLI/UI/Argo caller must move in the same release; old clients get errors.
  Affects: `internal/resolve`, `internal/api/router.go`, `cmd/ans`, `test/filter`, docs; validation: AC-002, AC-016, AC-017.

- DEC-008 Make malformed `<ans:...>`/`ans:` a render error, not a literal
  Why: a stale `ans:project#field` must not reach a cluster as a plain string.
  Tradeoff: stricter than today; a typo fails the whole render (intended).
  Affects: `internal/resolve/parse.go`, filter tests; validation: AC-002, AC-016.

- DEC-009 Add a `delete_project` FSM command and `Store.DeleteProject`
  Why: project deletion must remove the encrypted record on every node; a soft delete would need tombstones and read filtering.
  Tradeoff: new FSM/bbolt/store contract and Raft tests.
  Affects: `internal/store/store.go`, `internal/store/{bbolt,raft}`, `storetest`; validation: AC-004, `test/raft`, restore drill.

- DEC-010 Make the UI secret-centric with a Fields/JSON toggle and fetch-on-reveal
  Why: the user edits a secret, not a field; loading values only on Reveal keeps the audit meaningful and the default masked.
  Tradeoff: project detail returns field names only, so the secret screen needs a project metadata request plus a reveal request.
  Affects: `ui/src/pages/{Project,Secret}.tsx`, `ui/src/api.ts`, Playwright; validation: AC-013, AC-015.

- DEC-011 Project create/delete is admin-only; secret create/delete is project or secret editor
  Why: projects and grants are an admin concern; secret editors need to manage pre-provisioned secrets without project-wide rights.
  Tradeoff: no self-service project creation.
  Affects: `internal/api/authorize.go`, handlers, UI buttons; validation: AC-004, AC-005, AC-014.

- DEC-014 Amend the constitution to 1.4.0 before implementation
  Why: the hierarchy, secret scopes and grammar are non-negotiables; the current text only allows per-project roles and the old grammar.
  Tradeoff: an extra artifact/gate before code.
  Affects: `CONSTITUTION.md`, `.speckeep/constitution.summary.md`; validation: constitution gate, summary ≤200 words.

## Incremental Delivery

### MVP (First Value)

- Schema 2 + authz scopes + store delete + project/secret/field API + client + CLI + resolver.
- Covers AC-001..AC-011, AC-016 (backend/CLI part), AC-018.
- Readiness: the validation path above plus `go test -race ./internal/... ./cmd/...`.

### Iterative Expansion

1. UI projects/secrets/editor/Access -> AC-012..AC-015.
2. Hard-break docs, Argo/filter goldens, examples, constitution summary -> AC-016, AC-017.
3. Full regression, compose e2e, leak/restore/raft drills -> all ACs.

## Sequencing Notes

- Amend the constitution and write contracts/data model first; model + store + authz land before handlers.
- Handlers before client/CLI; resolver runs in parallel once refs are fixed. UI starts after the API shape is stable.
- Wipe `data/`/`devkeys/` only after the schema-2 backend is built; rebuild the plugin image with the new CLI in the same release.

## Risks

- Hard break loses access to old data.
  Mitigation: backup instructions, `schema_unsupported` with a fresh-store message, no silent partial reads.
- Secret-bound callers see sibling metadata or values.
  Mitigation: centralized visibility helpers, three-role API tests, no values in project payloads.
- Authz mistakes in field/secret paths.
  Mitigation: one authorize helper per scope, expanded `matrix_test.go`, authz contract tests.
- Raft delete diverges across nodes/snapshots.
  Mitigation: FSM tests, `test/raft`, restore drill, one command through the leader.
- UI overwrites a concurrent edit or Argo breaks silently.
  Mitigation: `if_revision`/409 reload; filter goldens, docs, plugin rebuild, parse-error tests.
- Constitution/docs/examples drift.
  Mitigation: amendment first, summary update, rewrite `examples/cli`, reset compose data.

## Rollout and Compatibility

- No migration: operators back up, recreate the store, then recreate projects/secrets; manifests move to `ans:project/secret#field` before upgrade.
- Rebuild the plugin image and CLI with the same commit; restart with a fresh data directory; watch `forbidden`, `schema_unsupported`, `not_ready`.
- Development compose: stop the stack, remove `data/` and `devkeys/`, start the schema-2 image.

## Validation

- `go test -race ./internal/... ./cmd/...`; `go test ./test/filter/... ./test/leak ./test/restore ./test/raft`.
- `make test-ui && make ui-check`; Playwright checklist in `docs/ui.md`.
- `helm lint deploy/helm`, `docker compose config`, `bash -n test/e2e-kind/*.sh`.
- Manual: first validation path, secret-only UI viewer, JSON import/export, schema-1 rejection.

## Constitution Compliance

- Conflicts: per-project-only roles and the old `ans:<name>#<field>` grammar are non-negotiables in 1.3.0.
- Resolution: amend to 1.4.0 for project/secret scopes, the new grammar and the documented hard break; keep per-field ACL out and key custody unchanged.
- No other conflicts: ciphertext-only storage, deny-by-default, hash-only tokens and audit rules remain.

# Anchor Safe: Encrypted Local Secret Core Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/api.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: any AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| go.mod, Makefile, .gitignore | T1.1 |
| internal/model | T1.2, T3.2 |
| internal/store (interface, storetest) | T1.3 |
| internal/crypto | T1.4, T3.2, T3.3 |
| internal/config | T1.5, T3.3 |
| internal/audit | T1.6, T2.7 |
| internal/store/bbolt | T2.1, T3.1, T3.3 |
| internal/api | T2.2, T3.1, T3.2, T2.7, T3.4 |
| internal/client | T2.3 |
| cmd/ans | T2.4, T3.1 |
| cmd/ans-backend | T2.5 |
| deploy/compose, README.md | T2.6, T4.2 |
| test/leak | T2.6, T4.1 |

## Implementation Context

- MVP Goal: create, read and batch-resolve encrypted fields through CLI and HTTP, with ciphertext-only storage.
- Acceptance Boundaries: `AC-001`, `AC-002`, `AC-003`, `AC-006`, `AC-009`, `AC-010` first; remaining ACs in Phase 3.
- Key Rules: only `ans-backend` holds the key; no plaintext in logs, audit or store; fail closed on any unresolved or undecryptable value; `chi`, `viper`, `cobra` per constitution.
- Data/Domain Invariants: AAD `ans:v1|<store_id>|<project>|<revision>`; record `v=1`, `alg=TINK_AES256_GCM`, `revision` monotonic +1 per write; document `schema=1` with `project` and `revision` matching the record; project `^[a-z0-9][a-z0-9.-]{0,62}$`, field `^[a-z0-9][a-z0-9._-]{0,127}$`; value <= 64 KiB, document <= 1 MiB.
- Contracts/Protocols: `/v1` JSON per `contracts/api.md`; `Authorization: Bearer`; `Cache-Control: no-store`; resolve is all-or-nothing (max 256 refs) and returns `404` with `details.missing` and no values.
- Proof Signals: `go test -race ./...` output, `storetest` suite passing on bbolt, leak test with zero marker matches, CLI transcript of set and get.
- Out of Scope: Raft, Kubernetes and Helm, Argo CMP, placeholder grammar, UI, value history, per-project authz, KMS, backups.

## Phase 1: Foundation

Goal: establish the module, the data contract, the crypto boundary and the storage interface before any HTTP surface exists.

- [x] T1.1 Scaffold the Go module with pinned dependencies and Makefile targets `build`, `test`, `lint`, `dev`; ignore `data/`, `devkeys/`, `/ans*`. Touches: go.mod, go.sum, Makefile, .gitignore
      Proof: chore Makefile
      Proof: chore go.mod
- [x] T1.2 Define `Document`, `FieldEntry` and `Record` types, name regexes, size limits and the AAD builder with table-driven tests. Touches: internal/model/model.go, internal/model/model_test.go
      Proof: code internal/model/model.go AAD
      Proof: test internal/model/model_test.go TestDocumentRoundTripAndValidate
- [x] T1.3 Define the `Store` interface, sentinel errors (`ErrNotFound`, `ErrRevisionConflict`) and a reusable `storetest` contract suite. Touches: internal/store/store.go, internal/store/storetest/storetest.go
      Proof: code internal/store/store.go Store
      Proof: test internal/store/storetest/storetest.go Run
- [x] T1.4 Implement Tink keyset generation and loading, encrypt and decrypt with AAD, and refusal of keyset files readable by group or others. Touches: internal/crypto/crypto.go, internal/crypto/crypto_test.go
      Proof: code internal/crypto/crypto.go LoadOrCreate
      Proof: test internal/crypto/crypto_test.go TestDecryptRejectsRebinding
- [x] T1.5 Implement viper configuration with precedence flags > env (`ANS_*`) > file > defaults and a redacted startup summary. Touches: internal/config/config.go, internal/config/config_test.go
      Proof: code internal/config/config.go Load
      Proof: test internal/config/config_test.go TestFlagBeatsEnvironment
- [x] T1.6 Implement the JSON audit emitter: one event per operation, `ciphertext_sha256`, never a value. Touches: internal/audit/audit.go, internal/audit/audit_test.go
      Proof: code internal/audit/audit.go Emit
      Proof: test internal/audit/audit_test.go TestEmitWritesOneValueFreeJSONEvent

## Phase 2: MVP Slice

Goal: make create, read and resolve work end to end through the CLI and compose; content of `AC-001`, `AC-002`, `AC-003`, `AC-006`, `AC-009`, `AC-010`.

- [x] T2.1 Implement the bbolt adapter (`meta`, `projects` buckets) and pass `storetest` against it. Touches: internal/store/bbolt/bbolt.go, internal/store/bbolt/bbolt_test.go
      Proof: code internal/store/bbolt/bbolt.go Open
      Proof: test internal/store/bbolt/bbolt_test.go TestContract
- [x] T2.2 Implement the chi router, middleware (request ID, bearer auth, no-store, recover) and handlers for `PUT`/`GET` field, `POST /v1/resolve`, `healthz`, `readyz`, plus the shared error model. Touches: internal/api/router.go, internal/api/handlers.go, internal/api/middleware.go, internal/api/errors.go, internal/api/auth.go
      Proof: code internal/api/router.go New
      Proof: test internal/api/api_test.go TestPutGetAndAudit
- [x] T2.3 Implement the typed HTTP client used by the CLI and later by the CMP. Touches: internal/client/client.go, internal/client/client_test.go
      Proof: code internal/client/client.go PutField
      Proof: test internal/client/client_test.go TestPutAndGet
- [x] T2.4 Implement cobra commands `ans set` and `ans get` with raw-byte stdout and exit-code mapping. Touches: cmd/ans/main.go, cmd/ans/set.go, cmd/ans/get.go
      Proof: code cmd/ans/set.go newSetCommand
      Proof: code cmd/ans/get.go newGetCommand
- [x] T2.5 Wire the backend binary: config, key bootstrap, store open, router, signal shutdown. Touches: cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/main.go run
- [x] T2.6 Add the compose profile, README quickstart and the leak test that greps `data/`, captured stdout and audit lines. Touches: deploy/compose/docker-compose.yml, deploy/compose/.gitignore, README.md, test/leak/leak_test.go
      Proof: docs README.md
      Proof: test test/leak/leak_test.go TestMarkerNeverReachesDiskLogsOrAudit
- [x] T2.7 Prove the MVP: API tests for create and read, wrong key, resolve all-or-nothing, auth and audit events. Touches: internal/api/api_test.go, internal/audit/audit_test.go
      Proof: test internal/api/api_test.go TestResolveIsAllOrNothing
      Proof: test internal/api/api_test.go TestWrongKeyFailsClosed

## Phase 3: Core Implementation

Goal: cover the remaining acceptance criteria and the failure paths that change observable behavior.

- [x] T3.1 Implement `DELETE` field, `GET /v1/projects`, `GET /v1/projects/{project}` and the CLI `delete`, `projects`, `fields` commands. Touches: internal/api/handlers.go, internal/api/router.go, internal/api/api_test.go, internal/client/client.go, internal/store/bbolt/bbolt.go, cmd/ans/main.go, cmd/ans/delete.go, cmd/ans/projects.go
      Proof: code internal/api/handlers.go deleteField
      Proof: test internal/api/api_test.go TestDeleteListAndRevealProject
- [x] T3.2 Enforce name, value and document limits (`400`, `413`) and add the AAD rebinding test proving a copied record fails in another project. Touches: internal/api/validation.go, internal/api/handlers.go, internal/crypto/crypto_test.go
      Proof: code internal/api/validation.go requireValue
      Proof: test internal/crypto/crypto_test.go TestCopiedRecordCannotBeReboundToAnotherProject
- [x] T3.3 Prove config precedence, key-permission refusal, key reuse across restart and single-process store lock (`AC-013`). Touches: internal/config/config_test.go, internal/crypto/crypto_test.go, internal/store/bbolt/bbolt_test.go, internal/api/ready_test.go
      Proof: test internal/api/ready_test.go TestKeySurvivesBackendRestart
      Proof: test internal/store/bbolt/bbolt_test.go TestSecondProcessCannotOpen
- [x] T3.4 Cover round-trip edge cases (newlines, quotes, pipe, non-ASCII) and resolve limits (256 refs, 1 MiB body). Touches: internal/api/api_test.go, internal/model/model_test.go, internal/api/limits_test.go
      Proof: test internal/api/api_test.go TestArbitraryTextRoundTrip
      Proof: test internal/api/limits_test.go TestDocumentTooLarge

## Phase 4: Validation

Goal: prove the package is reviewable and leave operational notes.

- [x] T4.1 Run `go test -race ./...`, `storetest`, the leak test and the manual quickstart; fix findings and record evidence. Touches: Makefile, test/leak/leak_test.go, test/restore/restore_test.go
      Proof: chore Makefile
      Proof: test test/restore/restore_test.go TestRestoreDrill
- [x] T4.2 Finish README operational notes: key-loss warning, backup command, restore check, exit codes and troubleshooting. Touches: README.md, docs/runbook.md
      Proof: docs docs/runbook.md
      Proof: docs README.md

## Acceptance Coverage

- AC-001 -> T1.2, T1.3, T2.1, T2.2, T2.3, T2.4, T2.7
- AC-002 -> T2.6, T2.7, T4.1
- AC-003 -> T1.4, T2.2, T2.7
- AC-004 -> T2.1, T2.2, T3.1
- AC-005 -> T3.1
- AC-006 -> T2.2, T2.7, T3.4
- AC-007 -> T1.4, T3.2
- AC-008 -> T1.4, T3.3
- AC-009 -> T2.2, T2.7
- AC-010 -> T1.6, T2.2, T2.7
- AC-011 -> T1.2, T3.2
- AC-012 -> T1.2, T2.2, T3.4
- AC-013 -> T1.3, T2.1, T3.3

## Notes

- Phase ordering follows `plan.md`; nothing here needs a feature flag because there are no existing users.
- `storetest` is the contract `raft-ha` must satisfy; do not weaken it to make the bbolt adapter pass.
- Every `[x]` task needs a `Proof:` line; no task is done on "code compiles" alone.

## Converge Follow-ups

- [x] T5.1 Record the module documentation and map refresh produced by the follow-up `/spk-module-context` run, so trace drift is explained by a declared surface. Touches: REPOSITORY_MAP.md, internal/CONTEXT.md, cmd/CONTEXT.md, test/CONTEXT.md
      Proof: docs internal/CONTEXT.md
      Proof: docs cmd/CONTEXT.md
      Proof: docs test/CONTEXT.md
      Proof: docs REPOSITORY_MAP.md

# Anchor Safe: Per-Secret Storage Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/store.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: an AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `CONSTITUTION.md`, `.speckeep/constitution.summary.md` | T1.1, T3.3 |
| `internal/model` | T1.2 |
| `internal/crypto` | T1.3 |
| `internal/store`, `internal/store/storetest` | T1.4, T2.5 |
| `internal/store/bbolt` | T1.5 |
| `internal/store/raft`, `test/raft` | T1.6, T3.2 |
| `internal/api` | T2.1, T2.2, T2.3, T2.5 |
| `internal/client`, `cmd/ans`, `test/filter` | T2.4 |
| `ui`, `docs/ui.md` | T3.1 |
| `docs`, `README.md` | T3.3 |
| `test/leak`, `test/restore`, `Makefile` | T4.1 |
| `REPOSITORY_MAP.md`, `*/CONTEXT.md` | T4.2 |

## Implementation Context

- MVP Goal: schema 3 index + per-secret records, transactional writes, batch reads; the public API/CLI/UI/grammar stay unchanged.
- Acceptance Boundaries: `AC-001`..`AC-011`, `AC-013`, `AC-015`, `AC-016` in the storage/API MVP; `AC-012`, `AC-014`, `AC-017` in hardening.
- Key Rules: encrypted index stores names/IDs/revisions/field names only; secret records hold values; opaque IDs in keys; one FSM transaction; one leadership check per project read; schema 3 only.
- Data Invariants: index revision = CAS; secret revision = save token; index metadata must match the secret record (ID, project, revision, field names); no partial index/secret pair.
- Contracts: `contracts/store.md` (keys, `ProjectReader`, transaction, AAD, snapshots) and the existing external API/grammar.
- Proof Signals: store contract/FSM/snapshot tests, ciphertext-digest write-isolation test, API matrices, client/CLI/UI regressions, Docker smoke.
- Out of Scope: schema migration, key rotation, plaintext metadata, per-field ACL, API/grammar changes.

## Phase 1: Storage Foundation

Goal: make schema 3, typed encryption, the transactional store and both adapters real before touching handlers.

- [x] T1.1 Amend the constitution to 1.5.0 for the index/per-secret layout and typed AAD. Touches: CONSTITUTION.md, .speckeep/constitution.summary.md
      Proof: docs CONSTITUTION.md
      Proof: docs .speckeep/constitution.summary.md
- [x] T1.2 Implement schema 3 in `model`: `Index`, `SecretMeta`, `SecretDocument`, opaque IDs, typed AAD, validation and size limits. Touches: internal/model
      Proof: code internal/model/model.go
      Proof: test internal/model/model_test.go TestIndexRoundTripAndValidate
- [x] T1.3 Add typed index/secret encryption and decryption with kind/ID AAD; prove swapped records fail. Touches: internal/crypto
      Proof: code internal/crypto/crypto.go
      Proof: test internal/crypto/crypto_test.go TestIndexAndSecretAreNotInterchangeable
- [x] T1.4 Replace the store contract: `ProjectIndex`, `SecretRecord`, `ProjectReader`, `ReadProject`, transactional `PutProject`, prefix `DeleteProject`; update storetest/memory. Touches: internal/store, internal/store/storetest
      Proof: code internal/store/store.go
      Proof: test internal/store/storetest/storetest.go
- [x] T1.5 Implement the bbolt adapter: `projects` index bucket, `secrets` keyed `project/id`, batch reader and prefix delete. Touches: internal/store/bbolt
      Proof: code internal/store/bbolt/bbolt.go
      Proof: test internal/store/bbolt/bbolt_test.go TestPersistenceAcrossReopen
- [x] T1.6 Implement the Raft transaction (`index` + secret puts/deletes), prefix delete, batch reader, snapshot schema 3 and store adapter; update failover/restore tests. Touches: internal/store/raft, test/raft
      Proof: code internal/store/raft/fsm.go
      Proof: code internal/store/raft/snapshot.go
      Proof: test internal/store/raft/snapshot_test.go TestSnapshotRoundTrip
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory

## Phase 2: API on Index and Records

Goal: preserve every external contract while reading/writing the new storage.

- [x] T2.1 Move project handlers to the index: create/list/detail/delete, filtered counts, revisions, audit and project-delete cleanup. Touches: internal/api
      Proof: code internal/api/projects.go
      Proof: test internal/api/api_test.go TestProjectAndSecretLifecycle
- [x] T2.2 Move secret handlers to index + secret records: create/reveal/atomic replace/delete, `if_revision`, consistency checks and no partial updates. Touches: internal/api
      Proof: code internal/api/secrets.go
      Proof: test internal/api/api_test.go TestSecretAtomicReplace
- [x] T2.3 Move field handlers and resolve to `ReadProject` batch reads; preserve all-or-nothing, schema/corruption errors and audit. Touches: internal/api, internal/audit
      Proof: code internal/api/handlers.go
      Proof: test internal/api/matrix_test.go TestEndpointRoleMatrix
      Proof: test internal/api/api_test.go TestMissingSecretRecordFailsClosed
- [x] T2.4 Run compatibility regressions: client/CLI/filter/UI APIs and resolver behavior unchanged; fix only adapter fallout. Touches: internal/client, cmd/ans, test/filter, ui/src
      Proof: test internal/client/client_test.go
      Proof: test cmd/ans/cli_test.go
      Proof: test test/filter/golden_test.go TestGolden
- [x] T2.5 Add storage proof tests: one-secret write isolation by ciphertext digest, one VerifyLeader per read, index/secret corruption, performance shape. Touches: internal/store, internal/api
      Proof: test internal/store/storetest/storetest.go
      Proof: test internal/store/raft/store_test.go TestReadProjectUsesOneLeaderCheck
      Proof: test internal/api/api_test.go TestMissingSecretRecordFailsClosed

## Phase 3: Operations and Hard Break

Goal: prove replica behavior and document the schema change.

- [x] T3.1 Rebuild the embedded UI and run the existing browser checklist against schema 3; no UI contract change expected. Touches: docs/ui
      Proof: docs docs/ui.md
      Proof: docs docs/ui/secret-viewer.png
- [x] T3.2 Prove Raft failover, snapshot and node restore with one index and two secrets. Touches: internal/store/raft, test/raft
      Proof: test internal/store/raft/cluster_test.go TestThreeNodeReplicationAndFailover
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory
- [x] T3.3 Document schema 3: runbook backup/reset, auth/README schema references, `schema_unsupported`, no migration. Touches: docs/runbook.md, docs/auth.md, README.md
      Proof: docs README.md
      Proof: docs docs/runbook.md
      Proof: docs docs/auth.md
      Proof: docs CONSTITUTION.md

## Phase 4: Validation

Goal: leave the storage rewrite reproducible and reviewable.

- [x] T4.1 Run full regression and a fresh-store Docker smoke; update Makefile targets if needed. Touches: Makefile, test/leak, test/restore
      Proof: test test/leak/leak_test.go TestMarkerNeverReachesDiskLogsOrAudit
      Proof: test test/restore/restore_test.go TestRestoreDrill
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory
- [x] T4.2 Refresh module context and the repository map for the index/secret storage. Touches: REPOSITORY_MAP.md, internal/CONTEXT.md, internal/store/raft/CONTEXT.md
      Proof: docs REPOSITORY_MAP.md
      Proof: docs internal/CONTEXT.md
      Proof: docs internal/store/raft/CONTEXT.md

## Acceptance Coverage

- AC-001 -> T1.2, T1.4, T1.5, T1.6, T2.2
- AC-002 -> T1.2, T1.3
- AC-003 -> T2.1, T4.1
- AC-004 -> T2.2, T3.1
- AC-005 -> T2.2, T2.5
- AC-006 -> T1.4, T1.5, T1.6, T2.3
- AC-007 -> T1.6, T2.2
- AC-008 -> T1.5, T1.6, T2.1
- AC-009 -> T2.3
- AC-010 -> T2.1, T2.2, T4.1
- AC-011 -> T2.4, T3.1, T4.1
- AC-012 -> T1.6, T3.2
- AC-013 -> T2.2
- AC-014 -> T2.1, T2.2, T2.3
- AC-015 -> T1.1, T3.3, T4.1
- AC-016 -> T2.5, T4.1
- AC-017 -> T1.4, T2.5

## Notes

- The external HTTP/CLI/UI/grammar contracts are frozen; any diff there is a defect, not a feature.
- Never write an index and a secret in separate commands; the transaction is the invariant.
- Secret IDs are generated once and never exposed; do not derive them from names.
- Schema 3 is a fresh-store release; do not add a schema-2 fallback to pass a test.

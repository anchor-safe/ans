# Anchor Safe: Per-Secret Storage Plan

## Phase Contract

Inputs: `spec.md`, `data-model.md`, `contracts/store.md`, current store/API surfaces.
Outputs: `plan.md`, `data-model.md`, `contracts/store.md`.
Stop if: a decision would need a new requirement outside the spec — not the case.

## Goal

Replace the single project document with an encrypted project index and one encrypted record per secret. Writes touch only the changed secret plus a small index; project list/detail decrypt indexes only; reveal/resolve use one verified batch read per project. The public API, CLI, UI and resolver grammar stay unchanged; this is an internal schema-3 rewrite.

## MVP Slice

- Schema 3 model, typed index/secret crypto, transactional store contract, bbolt and Raft FSM/snapshot, project/secret/field API and batch reads.
- Covers `AC-001`..`AC-011`, `AC-013`, `AC-015`, `AC-016`.
- External clients continue to work unchanged; their tests are part of the MVP proof.

## First Validation Path

```bash
rm -rf /tmp/ans-v3
go run ./cmd/ans-backend --listen 127.0.0.1:18087 --data-dir /tmp/ans-v3 --token dev-token-0123456789 &
export ANS_TOKEN=dev-token-0123456789 ANS_BACKEND=http://127.0.0.1:18087
./bin/ans project create payments
./bin/ans secret create payments/database
./bin/ans set payments/database#password --value s3cr3t
./bin/ans secrets payments
./bin/ans get payments/database#password; echo
printf 'p: <ans:payments/database#password>\n' | ./bin/ans resolve
```

Then inspect the bbolt file: one `projects/payments` index and one `secrets/payments/<id>` record. Add a second secret, write a field in the first, and confirm the second record’s ciphertext digest is unchanged.

## Scope

- `internal/model`, `internal/crypto`, `internal/store`, `internal/store/{bbolt,raft}`.
- `internal/api` handlers for projects/secrets/fields/resolve; external responses unchanged.
- `internal/client`, `cmd/ans`, `ui/` only as compatibility tests (no contract change).
- `test/raft`, `test/leak`, `test/restore`, `test/filter` regressions.
- `CONSTITUTION.md` metadata/AAD/storage wording, `docs/runbook.md`, `docs/auth.md` where schema is mentioned.
- Untouched: ACL model, token format, resolver grammar, Helm topology, UI routes.

## Performance Budget

- Field write plaintext/ciphertext is bounded by one secret record plus the index; no other secret is read or written.
- Project list decrypts one index per visible project and zero secret records.
- Secret reveal is one store batch (index + one secret); resolve is one batch per project.
- Index plaintext ≤1 MiB (names/fields only); secret plaintext ≤1 MiB; value ≤64 KiB; 256 refs/resolve.

## Implementation Surfaces

- `internal/model` — `Index`, `SecretMeta`, `SecretDocument`, `NewSecretID`, schema-3 validation and typed AAD.
- `internal/crypto` — `EncryptIndex`/`DecryptIndex`, `EncryptSecret`/`DecryptSecret` over the generic record.
- `internal/store` — `ProjectIndex`, `SecretRecord`, `ProjectReader`, the new `Store` interface and sentinels.
- `internal/store/storetest` — contract suite and memory reference store.
- `internal/store/bbolt` — two buckets, prefix delete, batch reader.
- `internal/store/raft` — `put_project` transaction (`index` + secret puts/deletes), `delete_project` prefix, batch reader, snapshot schema 3, `test/raft`.
- `internal/api` — index-based project reads, transactional writes, secret reveal, resolve; same routes/JSON.
- `CONSTITUTION.md`, `docs/runbook.md`, `docs/auth.md` — schema 3/AAD wording.
- `test/restore`, `test/leak` — keep API-level proofs; `cmd/ans`, `internal/client`, `ui` — regression only.

## Bootstrapping Surfaces

- none: the packages, FSM, UI embed and CLI already exist; this feature replaces their storage contract.

## Architecture Impact

- Storage schema changes from 2 to 3; old records are rejected and a fresh store is required.
- AAD gains a record kind and secret ID; index and secret ciphertexts are not interchangeable.
- Raft commands now carry an index plus secret puts/deletes; snapshots include both buckets.
- External HTTP/CLI/UI/grammar contracts are unchanged; only internal reads/writes and revisions move.
- Project deletion becomes a prefix delete over secret records.

## Acceptance Approach

- AC-001 -> model/store tests inspect one index and one secret key per secret.
- AC-002 -> crypto tests swap records across IDs/projects; decrypt must fail.
- AC-003 -> project API tests + bucket scan; list/detail index-only, delete leaves no secrets.
- AC-004 -> secret create/reveal/put/delete tests; revisions and empty secret.
- AC-005 -> store test writes one field and compares the other secret’s ciphertext digest.
- AC-006 -> Raft reader counter: one VerifyLeader for index + requested secrets.
- AC-007 -> FSM stale-index test: no index/secret key changes.
- AC-008 -> delete project, scan `secrets/` prefix, second delete 404.
- AC-009 -> resolve tests with forbidden/missing refs and an allowed batch.
- AC-010 -> existing three-role API matrix + index filtering.
- AC-011 -> client/CLI/filter goldens and the UI browser checklist run unchanged.
- AC-012 -> three-node failover and node restore tests include two secrets.
- AC-013 -> stale secret save returns 409 and leaves both records unchanged.
- AC-014 -> audit tests for allow/deny; no value fields.
- AC-015 -> schema-1/2 fixture returns `schema_unsupported`; fresh-store runbook.
- AC-016 -> ciphertext sizes and decrypt/read counters prove the write/read shape.
- AC-017 -> missing/mismatched secret record returns a storage error with no values.

## Data and Contracts

- `data-model.md`: `DM-001` index, `DM-002` metadata, `DM-003` secret document, `DM-004` record.
- `contracts/store.md`: bucket layout, `Store` interface, `ProjectReader`, transaction/CAS, AAD, snapshot schema 3, errors.
- No external API contract changes; the existing routes/JSON remain the acceptance surface.
- AAD format changes; this is why the constitution needs a storage/AAD amendment.

## Implementation Strategy

- DEC-001 Encrypted index plus one record per secret
  Why: a field write must not rewrite other secrets; a project index keeps list/detail cheap.
  Tradeoff: two reads for a reveal, an index rewrite on every field write, and more FSM complexity.
  Affects: `internal/model`, `internal/store/*`, `internal/api`; validation: AC-001, AC-005, AC-016.

- DEC-002 Opaque secret IDs in keys, names only inside the encrypted index
  Why: keeps secret/field names out of bbolt keys and Raft commands while allowing stable record keys.
  Tradeoff: project list must decrypt one index per project; a lost index makes secret IDs undiscoverable.
  Affects: `model`, `store` keys, API; validation: AC-003, AC-010.

- DEC-003 One transactional FSM command for index + secret puts/deletes
  Why: an index entry and its secret record must never diverge on a failed write.
  Tradeoff: a larger command struct and a prefix-delete path.
  Affects: `raft/fsm.go`, `raft/store.go`, `store/storetest`; validation: AC-007, AC-008.

- DEC-004 `ReadProject` callback with one leadership check
  Why: reveal/resolve must not perform N VerifyLeader calls while still fetching only requested secrets.
  Tradeoff: a callback-scoped reader that is invalid outside the call; slightly unusual Store API.
  Affects: `store`, `bbolt`, `raft`, API reads; validation: AC-006.

- DEC-005 Index stores field names, revisions and updated times
  Why: project detail and counts need metadata without decrypting every secret.
  Tradeoff: every field write rewrites the small index as well as the secret.
  Affects: `model.Index`, API writes; validation: AC-003, AC-005.

- DEC-006 Index revision is the transaction CAS; secret revision is the save token
  Why: preserves project-level ordering while letting clients detect stale secret saves.
  Tradeoff: concurrent writes to different secrets still share an index revision and may retry.
  Affects: `model`, API, store; validation: AC-013.

- DEC-007 Keep the public API/CLI/UI/grammar unchanged
  Why: this feature is a storage rewrite, not a product break; clients should not change.
  Tradeoff: the API carries index/secret consistency checks and compatibility tests.
  Affects: `api`, `client`, `cmd/ans`, `ui`; validation: AC-011.

- DEC-008 Hard break schema 3 with no migration
  Why: nothing is deployed; a dual reader or offline migrator would add permanent complexity.
  Tradeoff: existing schema-1/2 stores must be recreated.
  Affects: `model`, `api`, `runbook`; validation: AC-015.

- DEC-009 Project delete is one prefix-delete command
  Why: an index deletion without secret records leaks ciphertext and blocks ID reuse.
  Tradeoff: the FSM must iterate `project/` keys in the same transaction.
  Affects: `raft/fsm.go`, bbolt, store tests; validation: AC-008.

- DEC-010 AAD includes record kind and secret ID
  Why: index/secret or secret/secret ciphertext swapping must fail authentication.
  Tradeoff: the AAD format changes and every existing record is unreadable (intended).
  Affects: `model`, `crypto`; validation: AC-002.

- DEC-011 API validates index/secret consistency after decryption
  Why: the index is metadata, not a second source of truth; a mismatch must fail closed.
  Tradeoff: an extra comparison per reveal/resolve.
  Affects: `api`; validation: AC-017.

- DEC-012 Amend the constitution to 1.5.0 for schema 3 and the new AAD
  Why: the constitution fixes storage/AAD wording and the storage format change must be recorded.
  Tradeoff: one docs/gate step before code.
  Affects: `CONSTITUTION.md`, `.speckeep/constitution.summary.md`; validation: constitution gate.

## Incremental Delivery

### MVP (First Value)

- Schema 3 model/crypto + store contract/bbolt/FSM/snapshot + project/secret/field API + batch reads.
- Covers AC-001..AC-011, AC-013, AC-015, AC-016; prove with `make test-scopes` plus storage tests.

### Iterative Expansion

1. Raft failover/restore and snapshot (AC-012), corruption tests (AC-017).
2. Documentation/hard-break wording (AC-015), audit regression (AC-014), client/CLI/UI/filter regression (AC-011).
3. Full compose and Docker smoke on a fresh schema-3 store (AC-016).

## Sequencing Notes

- Amend the constitution and settle `contracts/store.md` first; model/crypto before store.
- Store contract + bbolt + FSM before API; API before compatibility/regression.
- Keep the API JSON stable while changing the internals; use existing API tests as the regression harness.
- Rebuild the UI only for embedding; no UI source change is expected.
- Fresh store for every manual/docker test; never mix schema 2 and 3.

## Risks

- Index/secret divergence.
  Mitigation: one FSM transaction, CAS, consistency checks, corruption tests.
- Reader callback exposes stale data outside its scope.
  Mitigation: reader valid only inside `ReadProject`; no retained records; tests count one VerifyLeader.
- Prefix delete misses keys or deletes another project.
  Mitigation: keys are `project/` with validated names/IDs; prefix cursor tests.
- Snapshot restore misses one bucket.
  Mitigation: snapshot schema 3 test with index + two secrets; restore drill.
- API regression from the storage rewrite.
  Mitigation: keep all existing HTTP/CLI/UI tests green; no response-shape changes.
- Index grows with field names.
  Mitigation: 1 MiB record cap; names only; split projects; performance proof.
- Hard break surprise.
  Mitigation: `schema_unsupported`, fresh-store runbook, release note.

## Rollout and Compatibility

- Schema 3 only; back up and recreate the store. No migration command.
- No API/CLI/UI change; existing manifests keep working.
- Rebuild backend/plugin images; run the restore drill on schema 3 before release.
- Watch `schema_unsupported`, `corrupt`, and `not_ready` after the switch; the audit shape is unchanged.

## Validation

- `go test -race ./internal/model ./internal/crypto ./internal/store/... ./internal/api/... ./cmd/ans`
- `go test ./test/filter/... ./test/leak ./test/restore ./test/raft`
- `make test-scopes`, `make ui-check`, `go build -tags ui ./...`
- Docker build + fresh-store smoke; `helm lint`, `docker compose config`, `bash -n`.
- Manual first-validation path plus the existing UI checklist.
- Covers AC-001..AC-017 and DEC-001..DEC-012.

## Constitution Compliance

- Conflicts: the current constitution describes a project envelope containing schema-2 secrets and AAD without a record kind/secret ID.
- Resolution: amend to 1.5.0 for the index + per-secret layout and typed AAD; keep the single decryption boundary, ciphertext-only Raft, deny-by-default ACL and the public grammar unchanged.
- No public behavior change is intended; storage format is explicitly changed and documented.

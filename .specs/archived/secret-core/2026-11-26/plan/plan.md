# Anchor Safe: Encrypted Local Secret Core Plan

## Phase Contract

Inputs: `spec.md`, constitution. Outputs: `plan.md`, `data-model.md`, `contracts/api.md`. Stop if: spec too vague — not the case.

## Goal

Build the crypto, storage and HTTP layers as one binary (`ans-backend`) plus one CLI (`ans`), with the storage behind a small interface so the Raft adapter in `raft-ha` replaces one implementation instead of rewriting the API. Field names and plaintext never reach disk; the only persisted artifacts are a ciphertext record and a key file.

## MVP Slice

- Create, read and resolve path with a real key file and a real data directory: `AC-001`, `AC-002`, `AC-003`, `AC-006`, `AC-009`, `AC-010`.
- Everything else in the spec is added in the same feature but after the first path works.

## First Validation Path

```
docker compose up -d
ans set payments db-password --value 's3cr3t-<random>'
ans get payments db-password
grep -r 's3cr3t-<random>' data/ devkeys/ ; echo "matches: $?"
docker compose logs backend | grep -c 's3cr3t-<random>'
```
Four checks: value returns, grep finds nothing, logs find nothing, audit line is valid JSON. This validates `AC-001`, `AC-002`, `AC-010` in under two minutes.

## Scope

- `cmd/ans-backend`, `cmd/ans`, `internal/{config,crypto,store,model,api,audit,client}`.
- Local bbolt adapter, key bootstrap, token auth, audit to stdout, compose profile.
- Untouched boundary: no Raft, no Kubernetes manifests, no Helm, no placeholder parsing, no UI, no history.

## Performance Budget

- Create and read p99 < 100 ms with 100 fields (SC-003); resolve of 256 references p99 < 200 ms.
- Peak RSS < 64 MB; document cap 1 MiB keeps the whole-document rewrite cheap.

## Implementation Surfaces

- `go.mod`, `Makefile` — new; build, test, lint entrypoints.
- `internal/model` — new; `Record` (persisted) and `Document` (plaintext) types, validation regexes, size limits.
- `internal/crypto` — new; Tink keyset load and generate, AAD construction, encrypt and decrypt of a `Document` into a `Record` and back.
- `internal/store` — new; `Store` interface, sentinel errors, shared contract test suite.
- `internal/store/bbolt` — new; the only adapter in this slice, owns buckets `meta` and `projects`.
- `internal/config`, `internal/audit` — new; viper precedence with redacted summary; slog JSON emitter, one event per operation.
- `internal/api` — new; chi router, middleware (request id, auth, no-store, recover), handlers, error model.
- `internal/client` — new; typed HTTP client shared by the CLI and, later, by the CMP.
- `cmd/ans-backend` — new; wiring only.
- `cmd/ans` — new; cobra commands `set`, `get`, `delete`, `projects`, `fields`.
- `deploy/compose`, `test/leak` — new; backend with mounted data and key dirs; marker leakage test.
- `README.md`, `docs/runbook.md` — new; quickstart, key-loss warning, operational notes.

## Bootstrapping Surfaces

- `go.mod` with pinned dependencies; `Makefile` with `build`, `test`, `lint`, `dev`.
- `deploy/compose/` with `devkeys/` and `data/` ignored by git.

## Architecture Impact

- Establishes the HTTP contract consumed by `argo-resolver` and `web-ui`; a breaking change here forces changes in both.
- Establishes the record format consumed by `raft-ha`; the Raft FSM applies the same `Record` bytes, so the format is versioned now.
- No migration: no users, no stored data yet.

## Acceptance Approach

- AC-001 -> `PUT /v1/projects/{p}/fields/{f}` then `GET .../{f}`; surfaces `api`, `store/bbolt`, `crypto`; proof: CLI transcript and growth of the data file.
- AC-002 -> write an explicit marker, then run the leakage test over `data/`, captured stdout and audit lines; surfaces `crypto`, `audit`; proof: zero matches.
- AC-003 -> write with key A, restart with key B and with no key; surfaces `crypto`, `api`; proof: typed error code, `/readyz` 503, no value in the body.
- AC-004 -> two consecutive `PUT` calls and a read; surfaces `api`, `store`; proof: new value and `revision` increased by exactly one.
- AC-005 -> `DELETE` then `GET`; surfaces `api`, `store`; proof: 204, then `not_found`, field absent from `GET /v1/projects/{p}`.
- AC-006 -> `POST /v1/resolve` with a valid pair plus a missing field; surfaces `api`; proof: 404 with `missing`, `values` absent; retry without the missing ref returns both values.
- AC-007 -> copy a record blob under another project key in a test; surfaces `crypto`; proof: decrypt fails, store unchanged.
- AC-008 -> start on an empty data dir, stop, start again; surfaces `crypto`, `config`; proof: key file mode 0600, second read succeeds.
- AC-009 -> call each value endpoint without and with a wrong token; surfaces `api`; proof: 401 with no body data, `/healthz` still 200.
- AC-010 -> capture stdout for set, get and delete; surfaces `audit`; proof: exactly one parseable JSON line per call, marker absent.
- AC-011 -> submit bad names and an empty value; surfaces `model`, `api`; proof: 400 with codes, revision unchanged.
- AC-012 -> store newline, quote, pipe and non-ASCII text; surfaces `api`, `store`, `crypto`; proof: byte-identical comparison in a test.
- AC-013 -> start a second process on the same data dir; surfaces `store/bbolt`; proof: second exits non-zero with an explicit message, first still serves.

## Data and Contracts

- `data-model.md`: required — establishes the persisted record, document shape, AAD input and invariants.
- `contracts/api.md`: required — six endpoints plus the error model, consumed by two later features.
- Compatibility: `Record.v` and `Document.schema` are versioned now so `raft-ha` can reject or migrate older blobs explicitly.

## Implementation Strategy

- DEC-001 Store behind an interface with document-level writes
  Why: Raft later needs one deterministic command per write; if the API mutates fields directly, the FSM cannot replay.
  Tradeoff: every write rewrites the whole project document; acceptable at 1 MiB.
  Affects: `internal/store`, `internal/api`, `internal/model`.
  Validation: shared `storetest` suite passed by the bbolt adapter, reused unchanged by the Raft adapter.

- DEC-002 Tink keyset as the only key material, AAD string `ans:v1|<store_id>|<project>|<revision>`
  Why: reuse a reviewed keyset with key IDs and rotation instead of a custom format; AAD blocks blob rebinding.
  Tradeoff: keyset rotation re-encrypts on next write; no background rewrap in this slice.
  Affects: `internal/crypto`, `data-model`.
  Validation: AC-003, AC-007 plus golden vectors.

- DEC-003 Whole project as one document, field names inside the ciphertext
  Why: matches the product promise that the store is opaque; avoids leaking field names.
  Tradeoff: no field-level partial read; last writer wins on concurrent edits.
  Affects: `model`, `crypto`, `store`.
  Validation: AC-002, AC-004, plus a size-cap test.

- DEC-004 Store record as JSON with base64 ciphertext
  Why: the same bytes can travel as a Raft log command later; readable metadata (`revision`) is needed to build AAD before decryption.
  Tradeoff: ~33% size overhead; negligible at the cap.
  Affects: `model`, `store/bbolt`, `data-model`.
  Validation: record round-trip test; `raft-ha` reuses the type without change.

- DEC-005 Token auth with a constant-time compare and a redacted audit fingerprint
  Why: the slice is single-tenant; a shared token is the smallest thing that is not "open by default".
  Tradeoff: no per-caller authorization; a leaked token grants everything. Documented as out of scope.
  Affects: `api`, `config`, `audit`.
  Validation: AC-009, plus a test that the token never appears in logs.

- DEC-006 Resolve is all-or-nothing and capped
  Why: a render must not deploy partially resolved secrets; an uncapped request is a trivial DoS.
  Tradeoff: a single bad reference fails the whole batch; callers must fix the manifest.
  Affects: `api`, `contracts/api.md`.
  Validation: AC-006; limit tests at 256 refs and 1 MiB body.

- DEC-007 `ans get` writes raw bytes to stdout without a trailing newline
  Why: AC-012 requires byte-identical round-trip and later scripts will pipe the value.
  Tradeoff: terminal output can look glued to the prompt; `--json` is deferred.
  Affects: `cmd/ans`, `client`.
  Validation: AC-012 byte comparison via `cmp`.

- DEC-008 Key file is a Tink binary keyset on disk, mode 0600, refused if readable by group or others
  Why: the key must outlive restarts without an unseal step and without living next to the data.
  Tradeoff: the file is the root of trust; losing it loses the data. Documented loudly.
  Affects: `crypto`, `config`, `deploy/compose`.
  Validation: AC-008, permission-refusal test.

- DEC-009 Audit events carry `ciphertext_sha256`, never a value hash
  Why: a hash of a low-entropy secret is a dictionary oracle; a hash of the ciphertext is not.
  Tradeoff: no value-level correlation is possible; acceptable.
  Affects: `audit`, `api`.
  Validation: AC-010 and a review of the event schema.

- DEC-010 `readyz` fails when the key or store is unavailable; `healthz` stays liveness-only
  Why: Kubernetes and compose need different signals; a missing key must remove the instance from rotation.
  Tradeoff: two endpoints with different semantics.
  Affects: `api`.
  Validation: AC-003.

## Incremental Delivery

### MVP (First Value)

- `model` + `crypto` + `store` + `store/bbolt` + key bootstrap + `api` create, read and resolve + `client` + CLI `set` and `get` + audit + compose.
- Covers `AC-001`, `AC-002`, `AC-003`, `AC-006`, `AC-009`, `AC-010`.
- Ready when the First Validation Path passes.

### Iterative Expansion

1. `delete`, `projects`, `fields` + validation + size limits -> `AC-004`, `AC-005`, `AC-011`.
2. AAD rebinding test + permission refusal + single-process test -> `AC-007`, `AC-008`, `AC-013`.
3. Config precedence and redacted startup summary -> `AC-009` completeness.
4. Round-trip edge cases and README quickstart -> `AC-012`, `SC-001`.

## Sequencing Notes

- `model` and `crypto` first: every later surface depends on the record and AAD.
- `storetest` before the bbolt adapter: it is the contract `raft-ha` will be held to.
- API before CLI: the CLI is a thin client and must not grow logic that belongs on the server.
- Compose last: it only wires what already works.
- Nothing here needs a feature flag; there are no existing users.

## Risks

- AAD and revision drift makes stored data unreadable after a code change.
  Mitigation: golden vectors, a restart test, and `Record.v` + `Document.schema` versioning.
- Key file committed by accident or left world-readable.
  Mitigation: `.gitignore` for `devkeys/`, startup refusal on loose permissions, README warning.
- Whole-document rewrite amplifies the future Raft log.
  Mitigation: 64 KiB value / 1 MiB document caps; revisit before `raft-ha`.
- The bbolt adapter leaks single-writer assumptions into the API.
  Mitigation: no direct file access outside the adapter; `storetest` reused by the Raft adapter.
- A shared token is mistaken for authorization.
  Mitigation: documented limitation; `AccessPolicy` remains explicitly out of scope until multi-tenancy.

## Rollout and Compatibility

- No rollout: greenfield, no stored data. Compatibility contract: `Record.v = 1`, `Document.schema = 1`, AAD prefix `ans:v1`.
- Operational follow-up: audit events are the only production signal in this slice; no metrics yet.

## Validation

- `go test -race ./...` with table-driven tests per package.
- `storetest` contract suite against the bbolt adapter.
- Golden vectors for AAD and ciphertext round-trip.
- Leakage test: marker search across `data/`, stdout capture, audit JSON.
- Manual: the First Validation Path, then `cmp` on a binary-ish value.
- Covers AC-001..AC-013 and DEC-001..DEC-010.

## Constitution Compliance

- No conflicts. The slice deliberately defers Raft and Kubernetes packaging to later features; the constitution requires them for the MVP as a whole, not for this slice. `readyz` semantics, `no-store`, non-root and audit rules are implemented here.

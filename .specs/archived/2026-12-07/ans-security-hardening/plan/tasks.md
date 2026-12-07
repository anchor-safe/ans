# Security Hardening Tasks

## Phase Contract

Inputs: `spec.md`, constitution, module contexts for `internal/api`, `internal/store`, `internal/store/raft`, `cmd`.
Outputs: patched toolchain, authorized registration, validated AppRefs/snapshots, fail-fast key startup, tests and docs.
Stop if: a change would require a schema migration beyond the additive `can_register_apps` field.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `go.mod`, backend/plugin Dockerfiles | T1.1 |
| CI workflows | T1.3 |
| `internal/authz`, `internal/api/identities.go` | T2.1, T2.2 |
| `internal/api/applications.go` | T2.2 |
| `internal/store/store.go`, `internal/store/refindex` | T2.3 |
| `cmd/ans-backend/main.go`, `internal/crypto` | T3.1 |
| `internal/store/raft/snapshot.go` | T3.2 |
| docs, module contexts, changelogs | T2.4, T4.2 |
| focused and full test suites | T1.2, T2.1–T2.3, T3.1–T3.2, T4.1 |

## Implementation Context

- MVP Goal: close P0 security gaps without changing the on-disk schema except the additive `can_register_apps` identity boolean.
- Acceptance Boundaries: AC-001 — AC-006.
- Key Rules:
  - Deny by default; registration requires `can_register_apps` and view access to every referenced project/secret.
  - Never log or return tokens, key material, or secret values.
  - Admin/root bypass the capability check but still validate refs and source fields.
- Data/Domain Invariants:
  - `authz.Identity` JSON remains backward compatible; missing `can_register_apps` is false.
  - Ref keys remain stable for valid inputs; control characters are rejected.
  - A missing key file never creates a key on normal startup.
- Contracts/Protocols:
  - `POST /v1/applications/refs` returns `204` on success, `400 invalid_reference` on validation, `403 forbidden` on authz.
  - Identity create/update accepts optional `can_register_apps`.
- Proof Signals: focused tests, full race suite, `staticcheck`, `govulncheck`, `go build`, `go vet`.
- Out of Scope: audit/write atomicity, global lock, HTTP timeouts, readiness, snapshot streaming, metrics, chart hardening, release signing.

## Phase 1: Toolchain and Static Hygiene

Goal: remove reachable toolchain vulnerabilities and make static analysis a gate.

- [x] T1.1 Pin Go 1.26.11 in `go.mod` and both Dockerfiles; run `go build ./...` and `go test -race ./...` on the new toolchain. Touches: go.mod, go.sum, deploy/backend/Dockerfile, deploy/plugin/Dockerfile
      Proof: command exit=0 go build ./...
- [x] T1.2 Fix all `staticcheck ./...` findings: remove unused functions, honour the `TransferLeader` timeout, replace deprecated `bolt.ErrTimeout`, and clean test/client/style findings. Touches: internal/api/authorize.go, internal/api/middleware.go, internal/api/validation.go, internal/api/identities_test.go, internal/client/client.go, internal/generate/credentials.go, internal/store/bbolt/bbolt.go, internal/store/raft/membership.go
      Proof: command exit=0 staticcheck ./...
- [x] T1.3 Add `govulncheck ./...` and `staticcheck ./...` to CI after `go vet`. Touches: .github/workflows/ci.yml
      Proof: code .github/workflows/ci.yml

## Phase 2: Registration Authorization and AppRef Validation

Goal: only a principal with the explicit capability and view access can mutate the refresh index; malformed source identity is rejected.

- [x] T2.1 Add the additive `CanRegisterApps` boolean to `authz.Identity`, expose `can_register_apps` on identity create/update/view, and keep older records defaulting to false. — Touches: internal/authz/authz.go, internal/api/identities.go, internal/api/identities_test.go, internal/authz/authztest/storetest.go, cmd/ans/token.go, internal/client/identity.go, internal/client/identity_test.go, cmd/module-context/context.md, internal/client/module-context/context.md
      Proof: test internal/api/identities_test.go TestIdentityCRUD
- [x] T2.2 Enforce admin/root or `can_register_apps` plus `CanViewSecret` on every referenced project/secret in `registerApplicationRefs`; emit a value-free deny audit and return `403`. Touches: internal/api/applications.go, internal/api/authorize.go, internal/api/applications_test.go
      Proof: test internal/api/applications_test.go TestRegisterApplicationRefsAuthorization
- [x] T2.3 Add `AppRef` source validation: reject C0 controls/DEL, cap namespace/name/repo/path/revision, and keep `AppRefKey` collision-safe for valid inputs. Touches: internal/store/store.go, internal/store/storetest/refs_test.go, internal/api/applications_test.go
      Proof: test internal/store/storetest/refs_test.go TestAppRefValidate
- [x] T2.4 Document the registration capability, update API/store module contexts, and add one changelog fragment per touched module. Touches: docs/argo.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/api/module-context/changelog/, internal/store/module-context/changelog/
      Proof: docs docs/argo.md

## Phase 3: Key Fail-Fast and Snapshot Validation

Goal: a missing key stops startup; a malformed Raft snapshot cannot replace FSM state.

- [x] T3.1 Use `crypto.Load` on normal startup, keep `LoadOrCreate` only for `--init-key`, return a clear non-zero error when the key is missing, and cover existing/missing/created key cases. Touches: cmd/ans-backend/main.go, internal/crypto/crypto.go, internal/crypto/crypto_test.go, cmd/module-context/context.md
      Proof: test internal/crypto/crypto_test.go TestLoadMissingKeyDoesNotCreate
- [x] T3.2 Call `Document.Validate` at the start of `FSM.Restore` and prove an invalid document leaves the previous FSM state unchanged. Touches: internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go, internal/store/raft/module-context/context.md
      Proof: test internal/store/raft/snapshot_test.go TestRestoreRejectsInvalidDocumentWithoutChangingState

## Phase 4: Validation and Closeout

Goal: leave a reviewable, gated package with docs aligned to behavior.

- [x] T4.1 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `staticcheck ./...`, `govulncheck ./...`, `helm lint deploy/helm`, and the focused hardening tests; record proofs. Touches: go.mod, .github/workflows/ci.yml, internal/api/applications_test.go, internal/store/storetest/refs_test.go, internal/store/raft/snapshot_test.go, internal/crypto/crypto_test.go
      Proof: command exit=0 go test -race ./...
- [x] T4.2 Update `docs/argo.md`, `docs/runbook.md`, `REPOSITORY_MAP.md` if entrypoints change, module contexts and changelog fragments for the shipped behavior. — Touches: docs/argo.md, docs/runbook.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, cmd/module-context/context.md, internal/client/module-context/context.md, internal/module-context/context.md, internal/api/module-context/changelog/, internal/store/module-context/changelog/, internal/store/raft/module-context/changelog/, cmd/module-context/changelog/, internal/client/module-context/changelog/, internal/module-context/changelog/, deploy/plugin/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.3, T4.1
- AC-002 -> T2.1, T2.2
- AC-003 -> T2.3
- AC-004 -> T3.1
- AC-005 -> T3.2
- AC-006 -> T4.1, T4.2

## Notes

- Registration remains best-effort for `ans generate`: a `403` is logged/metricized but never fails the render.
- Existing identities must be explicitly granted `can_register_apps`; editor/viewer bindings alone do not allow registration.
- `go.sum` changes only if `go mod tidy` reports them after the toolchain bump.

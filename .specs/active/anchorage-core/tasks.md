# Anchorage core Tasks

## Phase Contract

Inputs: `spec.md`, crypto/CLI module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the service needs the ans value API or a Kubernetes dependency.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/crypto/keyset.go | T1.1 |
| internal/anchorage/blob.go, store.go | T1.2 |
| internal/anchorage/service.go | T1.3 |
| internal/anchorage/server.go | T2.1 |
| cmd/ans-backend/anchorage.go, main.go | T2.2 |
| cmd/ans/anchorage.go, main.go | T2.3 |
| internal/anchorage/*_test.go | T3.1, T3.2, T3.3 |
| docs, module contexts, changelog | T4.1 |
| gates, evidence | T4.2 |

## Implementation Context

- MVP Slice: `ans-backend anchorage` serving `moored`/`underway`, encrypted file blob, token API and operator CLI.
- Acceptance Boundaries: AC-001..AC-005.
- Key Rules: no plaintext keyset on disk; no key material in status/logs; `/v1` requires the token; readiness is `anchorage_moored` until cast off.
- Data/Domain Invariants: Tink keyset bytes are unchanged; version increments on replace/import; `moor` wipes in-memory key material; `tow` copies keyset + KEK + version from a trusted peer.
- Contracts/Protocols: JSON envelope `ans-anchorage-1`; error envelope `{error:{code,message}}`; keyset transport is `application/octet-stream`.
- Proof Signals: Go tests, `go build`, CLI tests.
- Out of Scope: ans-backend key source, Kubernetes Secret/TokenReview, Helm, Compose profile.
- DEC-001: states are `moored`/`underway`; actions are `cast off`, `moor`, `take in tow`; recovery artifact is a `lifeboat`.
- DEC-002: full cold start is manual by design; there is no auto-unseal.
- DEC-003: peer tow transfers the KEK so a towed replica can still persist rotation.
- DEC-004: file store only in this package; the Kubernetes store comes with integration.
- DEC-005: release remains 0.7.0.

## Phase 1: Keyset and state

Goal: make the encrypted-at-rest keyset and the state machine solid before exposing HTTP.

- [x] T1.1 Add `GenerateKeyset` and `InspectKeyset` helpers over the existing Tink keyset format. Touches: internal/crypto/keyset.go
      Proof: code internal/crypto/keyset.go GenerateKeyset
- [x] T1.2 Implement the `ans-anchorage-1` envelope with Argon2id + AES-256-GCM and an atomic file store with 0600 permissions. Touches: internal/anchorage/blob.go, internal/anchorage/store.go, go.mod
      Proof: code internal/anchorage/blob.go sealNew
- [x] T1.3 Implement the service: init, cast-off, moor, status, replace, import, lifeboat and peer tow. Touches: internal/anchorage/service.go
      Proof: code internal/anchorage/service.go Service

## Phase 2: HTTP and CLI

Goal: expose the service safely and give the operator commands.

- [x] T2.1 Add the HTTP API with token auth, health/readiness, status, keyset GET/PUT, cast-off, moor, lifeboat, import and tow; optional TLS client CA. Touches: internal/anchorage/server.go
      Proof: code internal/anchorage/server.go Handler
- [x] T2.2 Add `ans-backend anchorage` with listen/data/token/passphrase/peers/TLS flags and `--init`; wire the subcommand. Touches: cmd/ans-backend/anchorage.go, cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/anchorage.go runAnchorage
- [x] T2.3 Add `ans anchorage status|cast-off|moor|lifeboat|recover`; wire the command group. Touches: cmd/ans/anchorage.go, cmd/ans/main.go
      Proof: code cmd/ans/anchorage.go newAnchorageCommand

## Phase 3: Tests

Goal: prove the custody boundary and the failure paths.

- [x] T3.1 Cover the envelope and file store: round trip, wrong passphrase, tamper, permissions, KDF bounds. Touches: internal/anchorage/blob_test.go, internal/anchorage/store_test.go
      Proof: test internal/anchorage/blob_test.go TestSealOpenRoundTrip
- [x] T3.2 Cover state transitions, keyset replace, lifeboat recovery and peer tow. Touches: internal/anchorage/service_test.go
      Proof: test internal/anchorage/service_test.go TestLifeboatRecovery
- [x] T3.3 Cover HTTP auth, moored readiness, keyset transport, cast-off/moor, import and tow. Touches: internal/anchorage/server_test.go
      Proof: test internal/anchorage/server_test.go TestCastOffKeysetReplaceAndMoor
- [x] T3.4 Cover the operator and server CLI argument paths. Touches: cmd/ans/anchorage_test.go, cmd/ans-backend/anchorage_test.go
      Proof: test cmd/ans/anchorage_test.go TestAnchorageCallReadsStatus

## Phase 4: Documentation and close

Goal: document custody, limits and operation, then run the gates.

- [x] T4.1 Add `docs/anchorage.md`, module context/changelog fragments and update the repository map. Touches: docs/anchorage.md, docs/runbook.md, REPOSITORY_MAP.md, internal/anchorage/module-context/context.md, internal/anchorage/module-context/changelog/, internal/module-context/context.md, internal/module-context/changelog/, cmd/module-context/context.md, cmd/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/anchorage.md
- [x] T4.2 Run `go test`, `go vet`, `make verify` and `make ui-check`; record evidence. Touches: .specs/active/anchorage-core/evidence.md, .specs/active/anchorage-core/smoke.log, .specs/active/anchorage-core/compose.log, .specs/active/anchorage-core/spec.md, .specs/active/anchorage-core/tasks.md
      Proof: manual .specs/active/anchorage-core/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T3.1
- AC-002 -> T1.3, T2.1, T2.2, T3.2, T3.3
- AC-003 -> T1.3, T2.1, T3.2, T3.3
- AC-004 -> T1.3, T2.1, T2.3, T3.2
- AC-005 -> T2.2, T2.3, T3.4

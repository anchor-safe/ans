# Security Hardening: Toolchain, Registration AuthZ, Key Fail-Fast

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, cmd/module-context/context.md

## Scope Snapshot

- In scope: close the P0 security findings: reachable Go stdlib vulnerabilities, unauthenticated refresh registration, silent key regeneration, and unvalidated AppRef/snapshot input.
- Out of scope: write consistency, global lock, HTTP timeouts, readiness, streaming snapshots, observability, chart PDB/NetworkPolicy, release signing (separate packages).

## Goal

Operators run the backend on a patched Go toolchain, and no authenticated-but-unauthorized caller can mutate the Argo refresh index. A missing key file stops startup instead of silently generating a new key, so existing ciphertext is never orphaned without an explicit error. Invalid application references and Raft snapshots are rejected before they reach the index or FSM.

## Context

- The backend currently calls `crypto.LoadOrCreate` on normal startup; a missing key file creates a new key.
- `POST /v1/applications/refs` sits behind authentication but has no authorization check.
- `AppRefKey` joins unvalidated source fields with NUL separators.
- `FSM.Restore` checks the schema but does not call `Document.Validate`.
- `govulncheck` reports 22 reachable stdlib vulnerabilities on Go 1.26.3; fixed through 1.26.11.

## Requirements

- RQ-001 `go.mod`, CI and container builds use Go 1.26.11+; `govulncheck` and `staticcheck` are CI gates.
- RQ-002 The registration endpoint requires admin or a new additive `can_register_apps` identity capability, plus view access to every referenced project/secret.
- RQ-003 `AppRef.Validate` rejects control characters and overlong namespace/name/repo/path/revision values; keys cannot collide through NUL injection.
- RQ-004 Normal startup loads the key with `crypto.Load` and fails fast when it is missing or unreadable; only `--init-key` may create a key.
- RQ-005 `FSM.Restore` validates the backup document before applying it; an invalid document leaves FSM state unchanged.
- RQ-006 Valid existing callers, identity documents, backups and refresh behavior remain compatible.

## Non-Goals

- Atomic audit with writes, per-project locks, HTTP server timeouts, readiness by leader.
- Streaming snapshots, metrics/tracing, PDB/NetworkPolicy, release signing.

## Acceptance Criteria

### AC-001 Patched toolchain and CI security gates

- **Given** a clean checkout
- **When** CI builds with the pinned Go version
- **Then** `go build`, `go test -race ./...`, `go vet`, `staticcheck ./...` and `govulncheck ./...` pass with no reachable stdlib vulnerability.
- Evidence: CI output and `go.mod`/Dockerfile version.

### AC-002 Registration authorization

- **Given** a viewer token without `can_register_apps`, a registrar token with it, and an admin token
- **When** each calls `POST /v1/applications/refs`
- **Then** the viewer gets `403`, the registrar and admin get `204`, and only authorized calls change the index.
- Evidence: API tests asserting status and `AppsForField` results.

### AC-003 AppRef input validation

- **Given** a registration containing a NUL/control character or an overlong source field
- **When** it is submitted
- **Then** the API returns `400 invalid_reference` and the index is unchanged.
- Evidence: table-driven validation tests.

### AC-004 Key fail-fast

- **Given** a data directory without a key file
- **When** `ans-backend` starts without `--init-key`
- **Then** it exits non-zero with a key-missing error and does not create a key.
- **Given** `--init-key`
- **When** it runs
- **Then** it creates a `0600` key.
- Evidence: startup and CLI tests.

### AC-005 Snapshot validation

- **Given** a Raft snapshot document with an invalid schema, missing store id, or duplicate/invalid refs
- **When** `FSM.Restore` runs
- **Then** it returns an error and the existing FSM state is unchanged.
- Evidence: snapshot tests comparing state before and after.

### AC-006 Regression safety

- **Given** the full suite
- **When** the package is complete
- **Then** existing unit, contract, leak, restore, raft, audit and kind-e2e expectations still pass.
- Evidence: `go test -race ./...`, `go vet`, `staticcheck`, `govulncheck`, focused tests.

## Assumptions

- Go 1.26.11 is available to CI and local builds.
- `can_register_apps` is additive to identity JSON and backups; older identities default to false.
- Operators can grant the plugin token the new capability; existing editor tokens are not implicitly allowed to register.

## Open Questions

- none

# Write Consistency: Atomic Audit, Per-Project Locks, HTTP Bounds

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/store/module-context/context.md, internal/store/raft/module-context/context.md, cmd/module-context/context.md

## Scope Snapshot

- In scope: make audited data/identity writes atomic, stop returning 503 after an already-applied side effect, replace the process-wide write lock with per-project locks, bound HTTP request lifetime and make readiness reflect the Raft leader.
- Out of scope: streaming snapshots, metrics/tracing, background-service shutdown, PDB/NetworkPolicy/TLS, release signing (ops package).

## Goal

A successful project, secret or identity mutation is either committed with its audit event or not committed at all. Concurrent writes to different projects no longer block each other or every read. Clients cannot hold a request open indefinitely, and `/readyz` stops advertising a follower that has no known leader. Cluster/backup/escrow admin actions report success once the effect happened and emit audit best-effort instead of returning a misleading 503.

## Context

- `emitCritical` runs after `PutProject`/`DeleteProject`; an audit failure returns 503 although the write committed.
- `Server.mu` is a global `RWMutex` held across leader verification, Raft apply and audit append; it blocks all reads during a write.
- `readyz` uses `StoreID`, which on Raft reads the local FSM without checking for a leader.
- `http.Server` has only `ReadHeaderTimeout`; no read/write/idle timeouts.
- Identity create/rotate already use `PutIdentityWithAudit`; update/delete do not.
- Raft and bbolt already have `appendAuditTx`; the FSM command already carries `Audit`/`AuditMax`.

## Requirements

- RQ-001 Add `store.AuditedStore` with `PutProjectWithAudit` and `DeleteProjectWithAudit`; bbolt and Raft apply data and audit in one transaction/command.
- RQ-002 Add `DeleteIdentityWithAudit` to `authz.AuditedStore`; identity update and delete use atomic audit on bbolt/Raft.
- RQ-003 API data/identity writes use the atomic path when available; fallback keeps the old path for in-memory test stores.
- RQ-004 Cluster membership, backup and key-escrow handlers emit audit best-effort and return the effect result, never 503 after the effect.
- RQ-005 Replace `Server.mu` on write paths with per-project locks; read handlers do not take the write lock.
- RQ-006 `http.Server` sets read, write, idle and header limits; handlers get a bounded context.
- RQ-007 `/readyz` requires a known leader (or a follower with a leader URL) before reporting ready.
- RQ-008 Existing API, storage, audit and refresh behavior remains compatible.

## Non-Goals

- Streaming/chunked snapshots and memory guards.
- Metrics, tracing, dashboards and alerts.
- Graceful shutdown of backup/escrow workers.
- PDB, NetworkPolicy, TLS termination and release signing.

## Acceptance Criteria

### AC-001 Atomic project/secret audit

- **Given** a project/secret mutation
- **When** the audit event is invalid or the audit append fails
- **Then** the data mutation is not visible and the API returns an error.
- Evidence: bbolt/Raft tests asserting both data and audit are absent after a failed atomic call.

### AC-002 Atomic identity update/delete

- **Given** an identity update or delete
- **When** the audit append fails
- **Then** the identity change is rolled back.
- Evidence: bbolt/Raft identity tests.

### AC-003 No 503 after effect

- **Given** a cluster membership, backup or key-escrow action that already happened
- **When** audit emission fails
- **Then** the API returns success for the effect and logs the audit failure.
- Evidence: handler tests with a failing audit sink.

### AC-004 Per-project concurrency

- **Given** concurrent writes to two projects
- **When** one write is slow
- **Then** the other project's write and reads are not blocked by a global mutex.
- Evidence: keyed-lock tests and race suite; no global `Server.mu` on handlers.

### AC-005 HTTP bounds and readiness

- **Given** a slow client or a leaderless follower
- **When** it connects or probes `/readyz`
- **Then** the server enforces read/write/idle limits and the follower reports `not_ready`.
- Evidence: server-config test and readiness test with a stub leader resolver.

### AC-006 Regression safety

- **Given** the full suite
- **When** the package is complete
- **Then** existing unit, contract, leak, restore, raft, audit and kind-e2e expectations still pass.
- Evidence: `go test -race ./...`, `go vet`, `staticcheck`, `govulncheck`, `helm lint`.

## Assumptions

- Atomic audit includes one event per data/identity mutation; multi-event batches are not required for these paths.
- Cluster membership/backup/escrow are admin actions where a best-effort audit is acceptable until an outbox exists.
- In-memory test stores may keep the fallback path.

## Open Questions

- none

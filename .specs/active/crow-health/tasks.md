# Crow's Nest node health Tasks

## Phase Contract

Inputs: `spec.md`, API/UI/Raft module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the probe needs a new persisted membership contract or a UI mutation.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/api/cluster_health.go, handlers.go, router.go | T1.1, T1.2 |
| cmd/ans-backend/main.go | T2.1 |
| ui/src/api.ts | T3.1 |
| ui/src/pages/Operations.tsx | T3.2 |
| internal/api/cluster_health_test.go | T4.1 |
| ui/src/pages/Operations.test.ts | T4.2 |
| deploy/compose/raft3-smoke.sh | T4.3 |
| docs, module context, changelog | T5.1 |
| gates, evidence | T5.2 |

## Implementation Context

- MVP Slice: `GET /v1/cluster/node` + `GET /v1/cluster/health` + Crow's Nest health table.
- Acceptance Boundaries: AC-001, AC-002, AC-003, AC-004.
- Key Rules: admin-only; local data only from `raft.Stats()`; probe URLs from configuration only; no token, no secret in responses; one node failure never fails the page.
- Data/Domain Invariants: `lag = leader_applied_index - member.applied_index`, omitted when unknown; `quorum` is `VerifyLeader`; missing API URL is an explicit row error, not a fake success.
- Contracts/Protocols: existing error envelope; `/v1/cluster/health` is leader-forwarded, `/v1/cluster/node` is local and never forwarded.
- Proof Signals: Go tests, Vitest, `make ui-check`, Compose smoke log.
- Out of Scope: pod health, mutation controls, persisted runtime voter URLs.
- DEC-001: peer URLs are derived from `raft-peers` order and `raft-probe-urls`, reusing the bootstrap map instead of a new contract.
- DEC-002: `readyz` is probed without a token; `/v1/cluster/node` uses the root token in-process.
- DEC-003: the page polls health every 10 seconds and keeps the manual Refresh.
- DEC-004: release remains 0.7.0.

## Phase 1: Backend contract

Goal: expose the local node view and the aggregate health view.

- [x] T1.1 Add the `ClusterHealthSource`/`NodeHealth` types, the local `/v1/cluster/node` handler and a shared readiness-reason helper. Touches: internal/api/cluster_health.go, internal/api/handlers.go
      Proof: code internal/api/cluster_health.go clusterNode
- [x] T1.2 Add `/v1/cluster/health` with parallel bounded probes, quorum confirmation, lag and per-node errors; register both admin routes and the `Options.ClusterHealth` field. Touches: internal/api/cluster_health.go, internal/api/router.go
      Proof: code internal/api/cluster_health.go clusterHealth

## Phase 2: Backend wiring

Goal: give the API the real node stats, member URLs and quorum check.

- [x] T2.1 Implement a `ClusterHealth` adapter in the backend: local `raft.Stats()`, the ID→API URL map from the configured peers, and `VerifyLeader`; pass it to `api.New`. Touches: cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/main.go clusterHealthAdapter

## Phase 3: UI

Goal: render node health in Crow's Nest.

- [x] T3.1 Add the health DTOs and `api.clusterHealth()`. Touches: ui/src/api.ts
      Proof: code ui/src/api.ts ClusterHealth
- [x] T3.2 Add the node-health panel with quorum, reachable/ready, applied, lag, last contact and error rows; poll every 10 seconds and include it in Refresh. Touches: ui/src/pages/Operations.tsx
      Proof: code ui/src/pages/Operations.tsx Operations

## Phase 4: Tests and drill

Goal: prove aggregation, failure isolation and the real Compose failover.

- [x] T4.1 Cover the local contract, admin denial, reachable/ready/unreachable/lag rows, missing URL and lost quorum. Touches: internal/api/cluster_health_test.go
      Proof: test internal/api/cluster_health_test.go TestClusterHealthAggregatesMembers
- [x] T4.2 Cover healthy, partially unreachable and no-quorum rendering without losing the rest of the page. Touches: ui/src/pages/Operations.test.ts
      Proof: test ui/src/pages/Operations.test.ts
- [x] T4.3 Extend the three-node drill to assert 3/3 healthy, 2/3 reachable after the leader stops, and 3/3 after restart. Touches: deploy/compose/raft3-smoke.sh
      Proof: manual .specs/active/crow-health/drill.log

## Phase 5: Documentation and close

Goal: document the endpoint, the page and the drill, then run the gates.

- [x] T5.1 Update UI/Raft docs, API/UI/backend module context and module changelogs. Touches: docs/ui.md, docs/raft.md, internal/api/module-context/context.md, internal/api/module-context/changelog/, cmd/module-context/context.md, cmd/module-context/changelog/, ui/module-context/context.md, ui/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/raft.md
- [x] T5.2 Run `make verify`, `make ui-check`, `make helm-lint`, the Compose drill and `speckeep check`; record evidence. Touches: .specs/active/crow-health/evidence.md, .specs/active/crow-health/drill.log, .specs/active/crow-health/spec.md, .specs/active/crow-health/tasks.md
      Proof: manual .specs/active/crow-health/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T2.1, T4.1
- AC-002 -> T1.2, T2.1, T4.1
- AC-003 -> T3.1, T3.2, T4.2
- AC-004 -> T4.3, T5.2

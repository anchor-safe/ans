# Crow's Nest node health

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, internal/store/raft/module-context/context.md, ui/module-context/context.md

## Scope Snapshot

- In scope: admin-only per-node health for the three-node cluster, backed by a local Raft stats endpoint and a leader-side probe, shown in Crow's Nest and exercised by the Compose drill.
- Out of scope: Kubernetes pod health, mutation controls, per-peer Raft replication counters that hashicorp/raft does not expose, persistent API URL registry for runtime voters.

## Goal

An administrator can see, without curl, whether every configured node answers its API, is ready, and is keeping up with the leader's applied index; a lost node shows as unreachable while the page and quorum state stay usable.

## Requirements

- RQ-001 Add admin-only `GET /v1/cluster/node` that returns the local node's `id`, `state`, `leader`, `term`, `last_log_index`, `applied_index` and `last_contact` from `raft.Stats()`.
- RQ-002 Add admin-only `GET /v1/cluster/health`, leader-forwarded, that probes every cluster member in parallel and returns `checked_at`, `quorum`, voter/reachable/ready counts, `leader_applied_index` and one row per member.
- RQ-003 Member rows carry `id`, `api_url`, `reachable`, `ready`, `ready_reason`, `state`, `term`, `last_log_index`, `applied_index`, `lag` and `error`; `lag` is leader applied minus member applied, omitted when unknown.
- RQ-004 Peer API URLs come only from the existing `--raft-peers`/`--raft-probe-urls` configuration; no request input is used as a probe target.
- RQ-005 `quorum` is the leader's own `VerifyLeader` result, not a count of HTTP answers.
- RQ-006 Each member probe uses a short timeout, parallel calls, a bounded response body, disabled redirects and the root bearer token; one failing node never fails the whole response.
- RQ-007 Crow's Nest shows the health table with reachable/ready badges, applied index, lag, last contact and the per-node error; it refreshes every 10 seconds while open and on Refresh.
- RQ-008 The Compose three-node drill asserts 3/3 healthy, 2/3 reachable after the leader stops, and recovery after restart.

## Non-Goals

- A Kubernetes pod/OOM/node-pressure view; Prometheus and kubectl remain the source for that.
- Voter add/remove, leader transfer, key rotation or backup controls on the page.
- Persisting `api_url` for voters added at runtime; such a voter is reported with an explicit missing-URL error.
- Per-peer last-contact/replication lag beyond what `raft.Stats()` and applied indexes provide.

## Acceptance Criteria

### AC-001 Local node stats

- Why: the leader cannot describe a peer without a peer-local view.
- **Given** a running Raft node, **When** an admin calls `GET /v1/cluster/node`, **Then** it returns that node's state, leader, term, log/applied indexes and last contact, and a scoped token gets `403`.
- Evidence: `internal/api/cluster_health_test.go`.

### AC-002 Cluster health aggregation

- Why: one row per node is the actual operational answer.
- **Given** three members with configured URLs, **When** an admin calls `GET /v1/cluster/health` on the leader, **Then** every row shows reachable/ready, the leader row is local, `lag` follows applied indexes, and `quorum` reflects `VerifyLeader`.
- **Given** one unreachable node, **Then** that row has `reachable:false` and an error while the other rows and HTTP 200 stay intact.
- Evidence: `internal/api/cluster_health_test.go`.

### AC-003 Crow's Nest rendering

- Why: the operator reads this page during an incident.
- **Given** a health response, **When** an admin opens `/operations`, **Then** the health table shows quorum, each node's reachable/ready state, applied index, lag and last contact; an unreachable node is visibly marked and the rest of the page still renders.
- Evidence: `ui/src/pages/Operations.test.ts`.

### AC-004 Compose drill

- Why: the endpoint must survive a real leader failure, not only mocks.
- **Given** the three-node Compose cluster, **When** `raft3-smoke.sh` runs, **Then** health reports 3 reachable/ready nodes, 2 reachable after the leader stops, and 3 reachable again after restart.
- Evidence: `deploy/compose/raft3-smoke.sh` run log.

## Assumptions

- Helm and Compose already pass `--raft-probe-urls` for every configured voter, including `basePath` in Kubernetes.
- A member missing from the configured map (runtime-added voter) cannot be probed; the response says so instead of inventing health.
- `readyz` stays unauthenticated, so the probe reads it without a token.
- Release stays at 0.7.0; no tag or push is part of this package.

## Open Questions

none — probe scope, quorum source and the compose drill were confirmed.

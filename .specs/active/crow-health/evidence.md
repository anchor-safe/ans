# Crow's Nest node health — evidence

Date: 2026-12-10
Branch: `feature/crow-health`

## Gates

| Gate | Result |
|---|---|
| `go build ./...` | pass |
| `go test ./internal/... ./cmd/... -count=1` | pass |
| `make verify` (`go vet` + `go test -race`) | pass |
| `make ui-check` (tsc + vite build + Vitest) | pass, 23 files / 110 tests |
| `make helm-lint` | pass, 0 failed (no chart change) |
| `RESET=1 deploy/compose/raft3-smoke.sh` | pass, exit 0, log in `drill.log` |

## AC evidence

### AC-001 Local node stats

- `internal/api/cluster_health_test.go` — `TestClusterNodeContract` checks `id`, `state`, `leader`, `term`, `last_log_index`, `applied_index`, `last_contact`.
- `TestClusterNodeRequiresAdmin` — a scoped identity gets `403`.
- Local handler reads only `NodeHealth` from the adapter (`internal/api/cluster_health.go`, `clusterNode`).

### AC-002 Cluster health aggregation

- `TestClusterHealthAggregatesMembers` — three members, one peer under a base path (`/ans`), one not-ready peer; asserts quorum, voter/reachable/ready counts, self row lag 0, follower lag 2, `key_mismatch` reason and `last_contact`.
- `TestClusterHealthIsolatesFailures` — closed peer URL and a member with no URL stay row errors while HTTP stays 200; counts are `1/3`.
- `TestClusterHealthReportsLostQuorum` — `ConfirmQuorum` failure yields `quorum:false` with a normal 200 body.
- `TestClusterHealthRequiresAdmin` — scoped identity gets `403`.
- `internal/api/cluster_health.go` probes in parallel with per-request `clusterProbeTimeout`, `io.LimitReader`, redirects refused, and a peer-reported ID mismatch rejected.

### AC-003 Crow's Nest rendering

- `ui/src/pages/Operations.test.ts` — node-health table renders quorum, `3/3 reachable`, follower state, lag, last contact; an unreachable node plus a missing URL keep the cluster/keys panels intact; `no quorum` still renders the table.
- `make ui-check` — TypeScript build and 110 Vitest tests pass.

### AC-004 Compose drill

`deploy/compose/raft3-smoke.sh` (full log: `drill.log`):

```text
== checking node health
health: 3/3 reachable and ready, quorum ok
== checking health with the stopped leader
health: 2/3 reachable, stopped node marked unreachable
== checking health after rejoin
health: 3/3 reachable, quorum ok
== raft3 smoke passed
```

The drill also writes through node0, reads through all three nodes, fails over, reads through the survivor, restarts the old leader and reads again. The value path was corrected to the current `project/env/secret` contract while extending the drill.

## Live sample

Collected from the local three-node stack:

```json
{
  "quorum": true,
  "voters": 3,
  "reachable": 3,
  "ready": 3,
  "leader_applied_index": 10,
  "members": [
    {"id": "node0", "reachable": true, "ready": true, "state": "Leader", "lag": 0},
    {"id": "node1", "api_url": "http://node1:8080", "reachable": true, "ready": true, "state": "Follower", "lag": 0},
    {"id": "node2", "api_url": "http://node2:8080", "reachable": true, "ready": true, "state": "Follower", "lag": 0}
  ]
}
```

## Limits

- `last_contact` is the raw `raft.Stats()` value; hashicorp/raft does not expose per-peer contact times.
- A voter added at runtime has no persisted API URL and is reported with an explicit missing-URL error.
- Kubernetes pod health stays out of scope.
- No live browser pass was run; UI proof is Vitest plus the production build.
- No backend data model or audit format changed; no secret values are read or returned.

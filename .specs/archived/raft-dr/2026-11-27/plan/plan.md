# Raft Disaster Recovery and Membership Plan

## Phase Contract

Inputs: `spec.md`, `contracts/cluster.md`, existing Raft/bootstrap/restore/Helm surfaces.
Outputs: implementation plan; no `data-model.md` (no store schema change).
Stop if: the restore approach cannot preserve the FSM data or membership safety.

## Goal

Make full-cluster recovery a deterministic seed-then-bootstrap flow, and add guarded live membership operations for one lost node. Keep the normal Helm bootstrap, PVC rejoin, single-node mode and secret format unchanged.

## MVP Slice

- Three fresh nodes seeded from one logical snapshot form a quorum and read data: AC-001, AC-005.
- Add/remove/replace voter with safety and auth: AC-002 through AC-004.
- Helm/runbook/test evidence: AC-006.

## First Validation Path

1. `go test -race ./internal/store/raft/` with the new 3-node DR suite.
2. `helm template` with restore enabled; all three init containers produce the same data dir.
3. Start three nodes with fresh `raft.db`; wait for a leader; read a value from each API.
4. Stop one node, remove it as dead, start a replacement, add it, wait for catch-up; read again.
5. Exercise unsafe removals and confirm they fail before changing the configuration.

## Scope

- `internal/store/raft`: membership methods, restore-seed bootstrap checks, catch-up probe.
- API/CLI: admin add/remove/transfer endpoints and `ans cluster` commands.
- Helm: optional restore init container that seeds every fresh pod from one snapshot.
- Docs/tests: recovery runbook, 3-node suite, negative safety cases.
- No UI, no data-format change, no automatic destructive action.

## Performance Budget

- Membership operations are admin-rate; no hot-path impact.
- Add-voter waits for configuration commit and, when `api_url` is supplied, a bounded catch-up poll; no unbounded loops.
- Restore seeding happens before the pod serves; it may extend first start but not steady-state latency.

## Implementation Surfaces

| Surface | Kind | Why |
|---|---|---|
| `internal/store/raft/membership.go` | new | Add/remove/transfer methods with safety and catch-up probes. |
| `internal/store/raft/node.go` | modified | Expose membership operations over Raft. |
| `internal/store/raft/membership_test.go` | new | Safety and 3-node tests. |
| `internal/api/cluster.go` | modified | Admin membership handlers and DTOs. |
| `internal/api/router.go` | modified | Register membership routes under the forward group. |
| `cmd/ans/cluster.go` | new | CLI add/remove/transfer commands. |
| `deploy/helm/values.yaml`, `backend-statefulset.yaml` | modified | Opt-in restore init container for every pod. |
| `internal/store/raft/bootstrap.go`, `cmd/ans-backend/main.go` | modified | Automatic bootstrap from the peer list; HTTP serves the probe before the decision. |
| `internal/store/raft/node.go`, `store.go` | modified | Per-term leader barrier before reads. |
| `deploy/compose/docker-compose.raft3.yml` | new | Local three-voter environment for failover and membership drills. |
| `docs/runbook.md`, `docs/raft.md` | modified | Full-cluster restore and lost-node replacement. |
| `.specs/active/raft-dr/contracts/cluster.md` | new | Membership API/CLI contract. |

## Bootstrapping Surfaces

- `contracts/cluster.md` defines the admin surface before handlers/CLI.
- `raft.Node` membership methods land before API/CLI wiring.
- Helm restore is opt-in and only seeds when `store.db` is absent; normal behavior is untouched.

## Architecture Impact

- Local: Raft node gains guarded membership operations; API exposes them; CLI wraps them.
- Cross-boundary: Helm init restore reads the data-backup S3 snapshot and key; all three pods must use the same snapshot.
- Compatibility: read-only `/v1/cluster` unchanged; normal bootstrap/rejoin/single-node unchanged; no schema change.

## Acceptance Approach

- AC-001 -> seed all three FSM dirs from one snapshot; start three voters; test leader and value read on all APIs.
- AC-002 -> stop one node, remove as dead, start replacement, add with `api_url`, poll catch-up; test data read.
- AC-003 -> negative tests for last voter, below-two, leader removal without transfer, duplicate/unknown and no leader.
- AC-004 -> API role matrix + forward + CLI + audit assertions.
- AC-005 -> existing bootstrap/PVC/single-node tests unchanged; compatibility test.
- AC-006 -> `helm template` restore mode, runbook drill and 3-node test evidence.
- AC-007 -> dedicated Compose file; smoke drill with 3 voters, failover and rejoin.
- AC-008 -> lowest-ID bootstrap, unreachable-peer deferral and existing-cluster skip tests; Compose start with no bootstrap flag.
- AC-009 -> repeated restore drill after a create+delete log; per-term leader barrier before reads.

## Data and Contracts

- Data model: **no change**.
- New external contract: `contracts/cluster.md` (admin membership endpoints/CLI; errors).
- Existing `/v1/cluster` read contract stays additive-compatible.
- Logical snapshot format and store schema unchanged.

## Implementation Strategy

- DEC-001 Seed all three nodes from the same snapshot instead of restore-one-then-add
  Why: a preloaded FSM is not represented in the empty Raft log, so empty followers cannot receive it from the leader reliably; seeding every FSM keeps the voters consistent before bootstrap.
  Tradeoff: every pod needs a restore init step and the same snapshot/key; startup is longer.
  Affects: Helm, restore CLI, tests.
  Validation: three seeded nodes form a quorum and return the restored value.

- DEC-002 Guarded restore init container per pod
  Why: StatefulSet PVCs are per pod; an init step can seed each fresh directory before the backend starts.
  Tradeoff: a failed download blocks that pod's start; the init must never overwrite an existing store.
  Affects: `backend-statefulset.yaml`, values, runbook.
  Validation: `helm template` and a fresh 3-pod restore drill.

- DEC-003 Membership methods on the Raft node behind admin API/CLI
  Why: Hashicorp Raft exposes AddVoter/RemoveServer only to the leader; centralizing checks in the node prevents unsafe handler logic.
  Tradeoff: the API/CLI must forward to the leader and surface consensus errors; no UI in v1.
  Affects: `internal/store/raft`, `internal/api`, `cmd/ans`.
  Validation: 3-node add/remove and role matrix.

- DEC-004 Minimum-two and dead-confirmation safety
  Why: removing the last voter or reducing the cluster to one voter destroys consensus; silently removing a healthy node is an outage.
  Tradeoff: operators must confirm `dead` and transfer leadership explicitly; some legitimate aggressive operations are refused.
  Affects: node methods, API contract, CLI.
  Validation: negative tests for last voter, below-two, leader removal and healthy-node removal without confirmation.

- DEC-005 Bounded catch-up probe, never a false success
  Why: AddVoter commits configuration before the follower has all data; reporting success early misleads the operator.
  Tradeoff: `api_url` is needed for a hard wait; without it the API returns `202 catching_up` and the operator polls.
  Affects: membership API/CLI, tests.
  Validation: added voter with a delayed API reports catching-up until its applied index catches the leader.

- DEC-006 Transfer leadership before removing the leader
  Why: removing the leader in place can leave the cluster without a leader if the transfer fails.
  Tradeoff: the operation can fail closed when no other voter is healthy.
  Affects: membership methods, API, CLI.
  Validation: leader-removal test with and without a transferable follower.

- DEC-007 Preserve the logical store ID; document cluster ID semantics
  Why: store ID participates in encryption AAD and must survive restore; a fresh Raft cluster ID is operational metadata.
  Tradeoff: `/v1/cluster` may show the restored logical cluster ID while Raft's internal cluster ID is new.
  Affects: docs, status, restore.
  Validation: restored read succeeds; status shows consistent store ID and member list.

- DEC-008 No UI in v1
  Why: membership changes are rare, dangerous and console-oriented; keeping them CLI/API avoids accidental clicks.
  Tradeoff: operators need `ans cluster` or HTTP.
  Affects: CLI/API/docs.
  Validation: CLI/API tests and docs; no UI route.

- DEC-009 Automatic bootstrap from the peer list
  Why: a per-node `--raft-bootstrap` role is easy to misconfigure and blocks identity-free configuration; every node should be described only by the same peer list.
  Tradeoff: every voter must be reachable before the first bootstrap, and the lowest ID is the only candidate; a missing node keeps the cluster not ready instead of guessing.
  Affects: `internal/store/raft/bootstrap.go`, `cmd/ans-backend`, Helm, Compose, tests.
  Validation: lowest-ID bootstrap, unreachable-peer deferral and existing-cluster skip tests; a three-node smoke with no bootstrap flag.

- DEC-010 Serve `/v1/cluster` before the cluster is ready
  Why: automatic bootstrap probes peer APIs, so the HTTP server must be listening before bootstrap; readiness reports `raft_bootstrapping` until the replicated identity exists.
  Tradeoff: early requests return 503 and `/v1/cluster` shows empty IDs until bootstrap completes.
  Affects: `cmd/ans-backend` startup order, readiness, Compose/Helm.
  Validation: three-node bootstrap and smoke test; `/readyz` reason during startup.

- DEC-011 One leader barrier per term before reads
  Why: a new or restarted leader replays its log; the FSM can briefly expose an intermediate state (for example, a deleted project during replay).
  Tradeoff: the first read in each term pays one barrier log entry and quorum round-trip.
  Affects: `internal/store/raft` read path, API latency after failover.
  Validation: repeated restore drill and read-after-restart test.

## Incremental Delivery

### MVP (First Value)

- Seed three FSM dirs from one snapshot and prove a 3-node quorum with data reads.
- Covers AC-001, AC-005.
- Validate with the new 3-node DR suite and Helm template.

### Iterative Expansion

- Add/remove/transfer membership methods and CLI/API: AC-002, AC-003, AC-004.
- Lost-node drill, safety refusals and docs: AC-006.
- Automatic bootstrap from the peer list and the local three-node environment: AC-007, AC-008.
- Validate before calling the feature complete.

## Sequencing Notes

1. Contract + Raft membership methods.
2. API/CLI.
3. Helm seed init and 3-node DR test.
4. Docs/runbook and negative drills.
- Restore init is opt-in and must never overwrite existing `store.db`.
- All three pods must receive the same snapshot and key before bootstrap.
- Keep `--raft-single` and normal bootstrap paths untouched.

## Risks

- Preloaded FSM with empty Raft logs can diverge if only one node is seeded.
  Mitigation: seed every voter, refuse partial restore mode, test all three.
- Old nodes still running during restore can create split-brain.
  Mitigation: restore mode requires fresh PVCs/stopped old cluster; docs and guard.
- Add-voter returns before data catch-up.
  Mitigation: bounded `api_url` probe; otherwise 202 catching-up.
- Leader removal can leave no leader.
  Mitigation: transfer first and fail closed.
- 3-node tests are timing-sensitive.
  Mitigation: deterministic leader waits, bounded timeouts, repeated CI runs.
- Cluster ID mismatch confuses operators.
  Mitigation: document logical vs Raft IDs and show store ID/member state.
- Helm init restore needs S3 credentials and the key at boot.
  Mitigation: existing Secrets, opt-in values, no credentials in ConfigMaps.

## Rollout and Compatibility

- Restore init disabled by default; normal install/rejoin unchanged.
- No schema/snapshot change.
- Membership routes are additive and admin-only.
- No automatic destructive action; every change is operator-triggered and audited.
- Monitor `/v1/cluster`, leader term, voter count and catch-up status.

## Validation

- Unit: membership safety, leader transfer, catch-up probe, 3-node seed/bootstrap.
- API/CLI: role matrix, forward, errors, audit.
- Helm: template restore mode; init guard on existing store.
- Integration: seed 3 → read; stop node → remove/add → read; unsafe refusals.
- Docs: full restore and lost-node drill.

## Constitution Compliance

- No conflicts: membership changes are admin-only and audited; no plaintext/key changes; normal deny-by-default and quorum semantics preserved; restore stays operator-driven.

# Raft Disaster Recovery and Membership Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `contracts/cluster.md`.
Outputs: ordered membership, restore-seed, CLI/API and validation tasks with acceptance coverage.
Stop if: a task requires automatic destructive action or a change to the snapshot format.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/store/raft/membership.go, membership_test.go, node.go | T1.1, T1.2 |
| internal/api/cluster.go, cluster_membership_test.go, router.go, cmd/ans-backend/main.go | T2.1 |
| internal/client/client.go, client_test.go | T2.2 |
| cmd/ans/cluster.go, cmd/ans/main.go, cmd/ans/cli_test.go | T2.2 |
| deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml | T3.1 |
| internal/store/raft/dr_test.go | T3.2 |
| docs/runbook.md, docs/raft.md | T4.1 |
| test/raft/dr_test.go, internal/api/cluster_membership_test.go | T4.2 |
| deploy/compose/docker-compose.raft3.yml, Makefile, REPOSITORY_MAP.md | T5.1 |
| deploy/compose/raft3-smoke.sh, docs/runbook.md | T5.2 |
| cmd/ans-backend/main.go | T5.0 |
| internal/store/raft/bootstrap.go, bootstrap_test.go, cmd/ans-backend/main.go, internal/config/config.go, internal/store/raft/CONTEXT.md | T5.3 |
| deploy/helm/templates/backend-statefulset.yaml, deploy/compose/docker-compose.raft3.yml, docs/raft.md, docs/runbook.md | T5.4 |
| internal/store/raft/node.go, store.go, internal/store/raft/CONTEXT.md | T5.5 |

## Implementation Context

- MVP Goal: seed three fresh nodes from one logical snapshot into a working quorum, and safely add/remove/transfer voters for one-node replacement.
- Acceptance Boundaries: AC-001 through AC-009; seed+quorum, automatic bootstrap, read freshness and membership safety first.
- Key Rules: seed all three FSM dirs; never overwrite `store.db`; remove only with `dead` confirmation; minimum two voters; transfer leader before removal; add-voter waits or reports catching-up; admin-only, audited, no UI; bootstrap from the peer list only, lowest ID is the candidate; a leader barriers once per term before reads.
- Data/Domain Invariants: store ID survives restore; FSM snapshot is seeded before bootstrap; empty `raft.db`; normal bootstrap/PVC rejoin/single-node unchanged; local nodes use separate data dirs and one shared key.
- Contracts/Protocols: `contracts/cluster.md`; additive `POST /v1/cluster/voters`, `POST /v1/cluster/voters/{id}/remove`, `POST /v1/cluster/leader-transfer`; read-only `/v1/cluster` unchanged.
- Proof Signals: 3-node seed/read test, add/remove/transfer safety tests, API/CLI role matrix, Helm template, runbook drill, Compose smoke output, bootstrap candidate tests.
- Out of Scope: automatic dead-node replacement, >3 voters, live restore into a running cluster, UI membership editing, schema/snapshot changes, TLS/backups/escrow in local Compose.
- DEC-001 seed all three; DEC-002 Helm restore init; DEC-003 raft membership behind admin API/CLI; DEC-004 min-two/dead confirmation; DEC-005 bounded catch-up; DEC-006 leader transfer; DEC-007 store ID vs cluster ID; DEC-008 no UI.

## Phase 1: Raft Membership Core

Goal: make membership changes safe and observable before exposing them.

- [x] T1.1 Add guarded membership methods — leader-only AddVoter, RemoveServer and LeaderTransfer; refuse last/below-two/unknown/duplicate; transfer leader before removal; tests cover each refusal. Touches: internal/store/raft/membership.go, internal/store/raft/membership_test.go, internal/store/raft/node.go
      Proof: test internal/store/raft/membership_test.go TestMembershipSafety
- [x] T1.2 Add the bounded catch-up probe — after AddVoter, poll an optional member API URL until applied index catches up or timeout; report catching-up instead of false success. Touches: internal/store/raft/membership.go, internal/store/raft/membership_test.go
      Proof: test internal/store/raft/membership_test.go TestWaitForVoter

## Phase 2: API and CLI

Goal: expose the safe surface to administrators without a UI.

- [x] T2.1 Add admin membership endpoints — add/remove/transfer under the forward group, `dead` confirmation, role matrix, audit and status of catching-up. Touches: internal/api/cluster.go, internal/api/cluster_membership_test.go, internal/api/router.go, cmd/ans-backend/main.go
      Proof: test internal/api/cluster_membership_test.go TestClusterMembershipRoleMatrix
- [x] T2.2 Add `ans cluster` commands and client calls — add-voter, remove-voter `--dead`, transfer-leader, status output; tests cover request/response and exit behavior. Touches: internal/client/client.go, internal/client/client_test.go, cmd/ans/cluster.go, cmd/ans/main.go, cmd/ans/cli_test.go
      Proof: test internal/client/client_test.go TestClusterMethods

## Phase 3: Restore Seed

Goal: turn a logical snapshot into a working three-voter cluster.

- [x] T3.1 Add the Helm restore-init path — opt-in values, per-pod init restore when `store.db` is absent, S3/key refs, no ConfigMap credentials. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml
      Proof: code deploy/helm/templates/backend-statefulset.yaml restore-data
- [x] T3.2 Prove seed-to-quorum — three FSM dirs seeded from one document, empty raft logs, bootstrap/quorum, value read through every API; partial seeding is refused or documented. Touches: internal/store/raft/dr_test.go
      Proof: test internal/store/raft/dr_test.go TestRestoreSeedThreeNodesToQuorum

## Phase 4: Validation and Runbook

Goal: prove recovery and replacement, including refusals.

- [x] T4.1 Document full-cluster restore and lost-node replacement — seed all three, bootstrap, TLS/address validation, dead confirmation, leader transfer, rollback. Touches: docs/runbook.md, docs/raft.md
      Proof: docs docs/runbook.md restore.enabled
- [x] T4.2 Run the DR drill and gates — seed 3/read, stop/remove/add/replace, unsafe removal/transfer failures, API/CLI auth, helm lint/template and race tests. Touches: test/raft/dr_test.go, internal/api/cluster_membership_test.go
      Proof: test test/raft/dr_test.go TestReplaceLostVoter

## Phase 5: Local Three-Node Environment

Goal: make the same bootstrap, failover and membership paths runnable locally without Kubernetes.

- [x] T5.0 Fix the bootstrap startup order — do not block the HTTP server on meta initialization; every node must answer the peer probe while bootstrap is decided. Touches: cmd/ans-backend/main.go
      Proof: chore deploy/compose/raft3-smoke.sh wait_cluster
- [x] T5.1 Add the dedicated three-node Compose file — three services, isolated data dirs, one shared key, peer/probe lists, configurable host ports, Makefile targets. Touches: deploy/compose/docker-compose.raft3.yml, Makefile, REPOSITORY_MAP.md
      Proof: chore deploy/compose/docker-compose.raft3.yml
- [x] T5.2 Add the smoke drill and docs — wait for 3 voters/leader, write and read through each node, stop/start one node, assert 2 → 3 voters and reads; document in the runbook. Touches: deploy/compose/raft3-smoke.sh, docs/runbook.md
      Proof: chore deploy/compose/raft3-smoke.sh
- [x] T5.3 Make bootstrap automatic from the peer list — all voters reachable and none owning a cluster, lowest voter ID bootstraps, no per-node role; serve `/v1/cluster` before the bootstrap decision. Touches: internal/store/raft/bootstrap.go, internal/store/raft/bootstrap_test.go, cmd/ans-backend/main.go, internal/config/config.go, internal/store/raft/CONTEXT.md
      Proof: test internal/store/raft/bootstrap_test.go TestBootstrapOnlyLowestID
- [x] T5.4 Remove the bootstrap role from deployments and docs — Helm/Compose pass only peers; `--raft-bootstrap` documented as recovery-only. Touches: deploy/helm/templates/backend-statefulset.yaml, deploy/compose/docker-compose.raft3.yml, docs/raft.md, docs/runbook.md
      Proof: code deploy/helm/templates/backend-statefulset.yaml raft-probe-urls
- [x] T5.5 Barrier the leader once per term before reads — a new or restarted leader must not serve an intermediate log-replay state. Touches: internal/store/raft/node.go, internal/store/raft/store.go, internal/store/raft/CONTEXT.md
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory

## Acceptance Coverage

- AC-001 -> T3.2, T4.2, T5.5
- AC-002 -> T1.1, T2.1, T2.2, T4.2
- AC-003 -> T1.1, T2.1, T4.2
- AC-004 -> T2.1, T2.2, T4.2
- AC-005 -> T3.2, T4.2, T5.0, T5.3, T5.5
- AC-006 -> T3.1, T4.1, T4.2
- AC-007 -> T5.0, T5.1, T5.2
- AC-008 -> T5.3, T5.4
- AC-009 -> T5.5

## Notes

- Keep the restore init opt-in; normal install and `--raft-single` stay untouched.
- Refuse partial seed mode rather than guessing how empty followers get data.
- No destructive operation without an explicit operator flag; no UI.

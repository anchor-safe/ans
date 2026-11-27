---
report_type: verify
slug: raft-dr
status: pass
docs_language: en
generated_at: 2026-11-27
---

# Verify Report: raft-dr

## Scope

- snapshot: three-node Raft disaster recovery, automatic bootstrap, guarded membership, local Compose environment and read freshness.
- verification_mode: deep
- artifacts:
  - CONSTITUTION.md
  - .specs/active/raft-dr/spec.md
  - .specs/active/raft-dr/plan.md
  - .specs/active/raft-dr/tasks.md
  - .specs/active/raft-dr/contracts/cluster.md
- inspected_surfaces:
  - internal/store/raft/bootstrap.go, membership.go, node.go, store.go, dr_test.go, bootstrap_test.go, membership_test.go
  - internal/api/cluster.go, router.go, cluster_membership_test.go
  - internal/client/client.go, client_test.go
  - cmd/ans/cluster.go, cmd/ans/main.go, cmd/ans-backend/main.go
  - deploy/helm/templates/backend-statefulset.yaml, deploy/helm/values.yaml
  - deploy/compose/docker-compose.raft3.yml, deploy/compose/raft3-smoke.sh
  - docs/runbook.md, docs/raft.md, Makefile, REPOSITORY_MAP.md

## Verdict

- status: pass
- archive_readiness: safe
- summary: all 14 tasks have observable proof, all 9 acceptance criteria are covered by passing tests or reproduced drills, and no blocker-level review finding was found.

## Checks

- task_state: completed=14, open=0; `verify-task-state.sh raft-dr` exits 0.
- acceptance_evidence:
  - AC-001 -> `TestRestoreSeedThreeNodesToQuorum` seeds three FSM dirs, bootstraps three voters, reads on every node and replicates a post-restore write; Helm `restore-data` init renders with S3/key refs and the `store.db` guard.
  - AC-002 -> `TestReplaceLostVoter` stops a voter, removes it as dead, starts a fresh replacement and adds it back with catch-up; `TestMembershipSafety` covers the guarded core.
  - AC-003 -> `TestMembershipSafety` covers duplicate, voter limit, dead confirmation, leader removal, below-two and unknown transfer; `TestClusterMembershipErrorMapping` confirms 409/503 mapping.
  - AC-004 -> `TestClusterMembershipRoleMatrix` checks viewer/editor 403, admin/root success and audit allow/deny; `TestClusterMembershipForwardsToLeader` and `TestCLIClusterCommands` cover forwarding and CLI.
  - AC-005 -> bootstrap, single-node, restore and three-node suites pass; default `helm template` renders the normal StatefulSet and `go test -race ./...` is green.
  - AC-006 -> `docs/runbook.md` contains the full-restore and lost-node procedures; `helm lint` passes, `helm template` contains the restore init only when enabled, and the Compose smoke passed.
  - AC-007 -> `docker-compose.raft3.yml` starts three nodes with isolated data dirs and one key; `raft3-smoke.sh` observed three voters, reads through all nodes, leader failover and rejoin.
  - AC-008 -> `TestBootstrapOnlyLowestID`, `TestBootstrapWaitsForPeers` and `TestBootstrapSkippedWhenPeerHasCluster` cover the candidate and safety rules; the smoke started the cluster with no `--raft-bootstrap`.
  - AC-009 -> `TestRestoreNodeDataDirectory` passed 60 consecutive race runs after the per-term `WaitLeaderApplied` barrier was added.
- implementation_alignment:
  - Automatic bootstrap is decided after the HTTP server starts; `BootstrapIfNeeded` requires every voter reachable, skips when any peer reports a cluster, and only the lowest voter ID calls `Bootstrap`.
  - `RemoveVoter` refuses dead=false, the last voter, below-two and leader removal; `TransferLeader` targets an existing voter; `WaitForVoter` bounds the catch-up poll.
  - `api_url` is restricted to the voter address host before the admin token is sent.
  - `Store.ReadProject` and `Store.ListProjects` call `VerifyLeader` and a once-per-term `WaitLeaderApplied` barrier.

## Verification Matrix

| AC-ID | Task IDs | Evidence | Verdict |
|---|---|---|---|
| AC-001 | T3.2, T4.2, T5.5 | `TestRestoreSeedThreeNodesToQuorum`; Helm `restore-data` rendering | pass |
| AC-002 | T1.1, T2.1, T2.2, T4.2 | `TestMembershipSafety`, `TestReplaceLostVoter`, `TestCLIClusterCommands` | pass |
| AC-003 | T1.1, T2.1, T4.2 | `TestMembershipSafety`, `TestClusterMembershipErrorMapping` | pass |
| AC-004 | T2.1, T2.2, T4.2 | `TestClusterMembershipRoleMatrix`, `TestClusterMembershipForwardsToLeader` | pass |
| AC-005 | T3.2, T4.2, T5.0, T5.3, T5.5 | bootstrap/single-node/restore suites; full `go test -race ./...` | pass |
| AC-006 | T3.1, T4.1, T4.2 | `docs/runbook.md`; `helm lint`; `helm template`; Compose smoke | pass |
| AC-007 | T5.0, T5.1, T5.2 | `docker-compose.raft3.yml`; `raft3-smoke.sh` 3-voter/failover/rejoin output | pass |
| AC-008 | T5.3, T5.4 | `TestBootstrapOnlyLowestID`, `TestBootstrapWaitsForPeers`, `TestBootstrapSkippedWhenPeerHasCluster`; smoke with no bootstrap flag | pass |
| AC-009 | T5.5 | `TestRestoreNodeDataDirectory` 60 consecutive race runs | pass |

## Errors

- none

## Warnings

- `internal/CONTEXT.md` is an uncommitted pre-existing module-context update from key-escrow; trace reports it as Unmapped and it is outside this feature.
- `/readyz` reflects store identity only; a restarted leader can be ready while the first read still performs the barrier. Data correctness is preserved.

## Review

- minor — internal/store/raft/node.go:WaitLeaderApplied — the barrier does not observe context cancellation, so a canceled read can wait up to the apply timeout.
- minor — cmd/ans-backend/main.go:parsePeers — duplicate peer IDs or addresses are not rejected before Raft configuration; a malformed peer list reaches Raft as a config error.
- minor — cmd/ans-backend/main.go:bootstrapRaft — the goroutine can outlive the HTTP server during shutdown and log a meta error after the store closes.

## Questions

- none

## Not Verified

- The kind-based `test/e2e-kind/raft.sh` was not rerun; Helm rendering and the local Compose drill cover the same bootstrap/failover paths.
- UI tests were not rerun; this feature has no UI changes.

## Next Step

- safe to archive

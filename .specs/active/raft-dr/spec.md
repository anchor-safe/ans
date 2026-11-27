# Raft Disaster Recovery and Membership

## Scope Snapshot

- In scope: restore a three-node cluster from one logical snapshot into a working quorum, and provide safe admin commands to add, remove or replace a voter.
- Out of scope: automatic replacement without an operator, more than three voters, live restore into a running cluster, key/escrow changes, and migration from schema 1/2.

## Goal

Turn the current manual PVC/re-bootstrap procedure into a repeatable disaster-recovery path: after restoring one logical snapshot, three fresh nodes form a quorum and serve the same data, and an operator can replace one lost node through a guarded, audited membership command instead of rebuilding the whole cluster. Normal install, PVC rejoin and single-node behavior stay unchanged.

## Primary User Flow

1. Starting point: an operator has a logical snapshot, the matching keyset and three fresh node data directories (or three PVCs).
2. Main interaction: they run the documented restore/bootstrap path; nodes seed the same FSM and form a three-voter cluster.
3. Outcome: `/v1/cluster` reports three voters, one leader, matching store data; reads return the restored values.
4. Single-node failure: the operator removes the stale voter if needed, starts the replacement pod, adds it as a voter, and waits for catch-up.
5. Failure/fallback: without quorum or a known leader, membership writes fail closed; removing the last voter or dropping below two voters is refused.

## MVP Slice

- Whole-cluster restore to a working 3-node quorum with readable data: AC-001.
- Safe add/remove/replace voter and no-quorum refusals: AC-002 through AC-004.
- Compatibility, operations evidence and local environment: AC-005, AC-006, AC-007, AC-008, AC-009.

## Scope

- `internal/store/raft`: membership operations, restored-FSM bootstrap, status/catch-up checks.
- `internal/api`: admin membership endpoints under the forward group.
- `cmd/ans` or `cmd/ans-backend`: explicit membership commands and restore/bootstrap flags.
- `deploy/helm`, runbook and tests for three fresh nodes, lost-node replacement and negative quorum cases.
- `deploy/compose`: a separate three-node local environment for testing bootstrap, failover and membership commands.
- Automatic cluster formation from one peer list, with no per-node bootstrap role.
- No data-model change; no change to the logical snapshot format.

## Context

- A normal three-node Helm install bootstraps automatically; a node with an intact PVC rejoins automatically. That path must not regress.
- A logical snapshot contains FSM data, identities and store metadata, but not `raft.db`, membership, peer TLS or a Raft log.
- `restore --raft` currently writes a fresh FSM `store.db`; the operator starts a single-node cluster and rebuilds peers manually.
- Raft membership today is read-only via `/v1/cluster`; there is no add/remove voter operation or CLI.
- The cluster uses stable StatefulSet IDs and shared peer TLS; a replacement pod can reuse the same ID after the stale voter is removed.
- Store ID participates in encryption AAD; a restore must preserve it. Cluster ID is operational metadata and may need explicit documentation after a fresh bootstrap.

## Requirements

- RQ-001 The restore path MUST support seeding three fresh nodes from one logical snapshot with the same store ID, data and identities.
- RQ-002 The restored nodes MUST form a three-voter quorum and serve reads without manual membership flags or a second copy of the data.
- RQ-003 An administrator MUST be able to add, remove and replace a voter on a live cluster through an explicit command/API.
- RQ-004 Membership writes MUST be leader-only/leader-forwarded, one at a time, and MUST wait for the new voter to catch up before reporting success.
- RQ-005 The system MUST refuse to remove the last voter, drop below two voters, remove an unknown voter, add a duplicate ID/address, or proceed without quorum/leader.
- RQ-006 Removing the current leader MUST transfer leadership first or fail closed; it MUST NOT silently leave the cluster leaderless.
- RQ-007 Membership operations MUST be admin-only, audited, and unavailable to scoped viewers/editors.
- RQ-008 Normal fresh install, PVC rejoin, single-node mode and the existing `/v1/cluster` contract MUST remain compatible.
- RQ-009 Helm/runbook MUST document the full-cluster restore, lost-node replacement, TLS/address validation and rollback; no destructive automatic action.
- RQ-010 A restored cluster MUST expose coherent store/cluster IDs and member state through `/v1/cluster`.
- RQ-011 A separate local Compose environment MUST start a three-voter cluster from the same key, keep node data isolated, and allow failover and membership checks without Kubernetes.
- RQ-012 Bootstrap MUST be automatic from the configured peer list: no per-node bootstrap role, exactly one cluster, deterministic candidate, and no bootstrap while a peer already owns a cluster.
- RQ-013 A newly elected or restarted leader MUST apply a current-term barrier before serving reads, so log replay never exposes an intermediate state.

## Out of Scope

- Automatic detection and replacement of a dead node without an operator.
- More than three voters or autoscaling the cluster.
- Live restore into a running quorum.
- Changing the key, key escrow, logical snapshot format or storage schema.
- Migrating existing single-node bbolt data into Raft.
- Peer TLS, backups or escrow in the local Compose environment; Helm remains the secure deployment path.

## Acceptance Criteria

### AC-001 Whole-cluster restore to quorum

- **Given** a logical snapshot and three fresh node data directories
- **When** the operator runs the documented restore/bootstrap path
- **Then** all three nodes seed the same FSM, form a quorum with one leader, and read the restored values.
- Evidence: 3-node integration test; `/v1/cluster` shows three voters; value read from each node.

### AC-002 Add, remove and replace a voter

- **Given** a healthy cluster and a replacement node with the same ID/TLS identity
- **When** the operator removes the stale voter and adds the replacement
- **Then** the new voter catches up, the cluster returns to three voters and reads still work.
- Evidence: 3-node test with a stopped node and a fresh data directory.

### AC-003 Membership safety

- **Given** a cluster with three, two or one voter
- **When** an operator attempts an unsafe removal, duplicate add or a change without a leader
- **Then** the operation is refused with a specific error before the configuration changes.
- Evidence: negative tests for last voter, below-quorum, unknown ID, duplicate address and no leader.

### AC-004 Authorization and audit

- **Given** an admin, editor and viewer
- **When** they call the membership endpoints/commands
- **Then** only the admin succeeds, follower calls forward to the leader, and every attempt is audited without secret material.
- Evidence: API role matrix, forward test and audit assertion.

### AC-005 Compatibility

- **Given** a fresh install, a restarted node with an intact PVC and a single-node deployment
- **When** the new code starts
- **Then** bootstrap/rejoin/single-node behavior is unchanged and the read-only cluster status still works.
- Evidence: existing bootstrap/restore tests plus the new 3-node suite.

### AC-006 Operations evidence

- **Given** the Helm values/runbook
- **When** an operator rehearses full-cluster restore and one-node replacement
- **Then** the steps, safety refusals, TLS/address checks and rollback are documented and reproducible.
- Evidence: runbook drill, `helm lint`, recorded test output.

### AC-007 Local three-node environment

- **Given** a clean checkout and the shared test key
- **When** the operator starts the dedicated Compose file
- **Then** three nodes form one leader and three voters, data written through any node is readable, and a stopped node rejoins without manual membership changes.
- Evidence: `docker compose config`, smoke script output showing 3 voters and reads after stop/start.

### AC-008 Automatic bootstrap without a role flag

- **Given** three fresh nodes that each receive the same peer list
- **When** they start with no per-node bootstrap flag
- **Then** exactly one cluster forms: all voters must be reachable, the lowest voter ID creates the configuration, the others join, and nothing bootstraps while a peer already owns a cluster.
- Evidence: bootstrap unit tests for lowest-ID, unreachable-peer and existing-cluster cases; Compose smoke with no `--raft-bootstrap`.

### AC-009 Read after restart reflects the final state

- **Given** a node whose log contains a create followed by a delete
- **When** it restarts, becomes leader and serves a read
- **Then** the read reflects the final state (the delete), not an intermediate replay state.
- Evidence: repeated `test/raft` restore drill with the per-term leader barrier.

## Assumptions

- Three voting nodes is the supported maximum; the replacement pod reuses a stable StatefulSet ID.
- The logical snapshot is sufficient to seed the FSM; membership is rebuilt by the new cluster bootstrap or explicit voter operations.
- The operator performs restore and membership changes; nothing destructive is automatic.
- Store ID is preserved by restore; cluster ID may be regenerated and must be documented coherently.
- Peer TLS/address validation uses the existing shared certificate/SAN model.

## Edge Cases

- Restore into one node only, then start the other two empty: must be either explicitly supported or refused with guidance.
- Add voter with an unreachable address: timeout/rollback, no partial membership.
- Remove leader without a transferable follower: refused.
- Node catches up but is not ready: status reports catching-up; adds do not report success early.
- Cluster ID in FSM differs from the new Raft cluster ID: documented and visible.
- Restore while old nodes are still running: refuse to avoid split-brain.

## Open Questions

- Should full-cluster restore require seeding all three nodes, or restore one node and add the other two as voters after a forced snapshot? The plan must choose one and document the failure mode.
- Should `remove-voter` be allowed for a healthy member, or only for a confirmed dead member? The plan must define the confirmation/force semantics.

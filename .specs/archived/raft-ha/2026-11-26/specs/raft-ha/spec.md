# Anchor Safe: Raft Replication

## Scope Snapshot

- In scope: replace the single-process store with a three-node Raft cluster that keeps serving through one node loss, with a shared key and a ciphertext-only log.
- Out of scope: multi-cluster replication, cross-region placement, adding new voters, and any change to the public API.

## Goal

The secret store survives the loss of a node without an operator: three backends elect a leader, replicate every write, and serve reads through the leader. The API, CLI and Argo plugin keep working unchanged; a client may address any ready node. Quorum loss fails closed rather than serving stale data.

## Primary User Flow

1. Starting point: a fresh Kubernetes cluster with the Anchor Safe chart installed in three-node mode.
2. The three pods start, bootstrap exactly once, elect a leader, and share one keyset.
3. The operator writes a secret through any ready node; the leader replicates it before acknowledging.
4. Outcome: any surviving node can serve the value after a leader change; the API contract is unchanged.
5. Failure path: one node dies — a new leader is elected and service resumes; two nodes die — requests fail closed with no partial or stale value.

## User Stories

- P1 Story: as the operator, losing a pod does not lose secrets or require manual failover.
- P1 Story: as the operator, I can restart a node and it rejoins without touching the cluster.
- P2 Story: as the security reviewer, I can prove the Raft log and snapshots contain no plaintext.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-003`, `AC-007` first: three nodes form a cluster, replicate a write, survive a leader loss, and keep the log opaque.

## First Deployable Outcome

A `kind` cluster with the chart in three-node mode: the operator writes a value, deletes the leader pod, reads the value from the new leader, and greps the node data directories for the plaintext marker.

## Scope

- Raft adapter behind the existing `Store` contract; the API layer is unchanged.
- StatefulSet with three replicas, a headless Service and one PVC per node.
- Leader election, write forwarding, leader-only reads with a quorum guard.
- Shared keyset across all nodes; replicated store and cluster identity.
- Append-only ciphertext log, periodic snapshots and FSM restore.
- TLS between peers, provisioned without manual steps.
- Cluster status endpoint and readiness semantics.
- Single-node mode for local development and the compose profile.
- Backup and restore drill for a node and for a fresh cluster.

## Context

- `secret-core` fixed the `Store` contract (`StoreID`, `ListProjects`, `GetProject`, `PutProject` with revision compare-and-swap) and the encryption AAD `ans:v1|<store_id>|<project>|<revision>`.
- The constitution requires exactly three voting nodes in production, ciphertext-only Raft entries, and encryption before `raft.Apply`.
- The current chart deploys a single backend; this feature replaces that workload shape.
- The API, CLI and Argo plugin must keep working without changes.

## Dependencies

- Cross-spec: `secret-core` — `Store` contract, API handlers, crypto, audit, key lifecycle.
- Libraries: `hashicorp/raft`, `raft-boltdb/v2`, `bbolt` (already used for the FSM).
- Platform: Kubernetes StatefulSet with stable pod identities and a headless Service; `kind` for end-to-end tests.

## Requirements

- RQ-001 Production runs exactly three voting nodes; a single-node mode exists only for local development and tests.
- RQ-002 A fresh install forms one cluster automatically and bootstraps exactly once; restarting pods never creates a second cluster.
- RQ-003 All nodes use the same keyset; key provisioning is automatic and never produces per-node keys.
- RQ-004 Only the leader applies writes. A follower forwards the request to the leader or rejects it; it never writes locally.
- RQ-005 Reads are served by the leader; a deposed leader must not return stale values.
- RQ-006 Raft log entries and snapshots contain ciphertext only; encryption happens before `raft.Apply` so the FSM is deterministic.
- RQ-007 The store identifier and cluster identifier are replicated state, identical on every node, and included in the AAD.
- RQ-008 A restarted node with existing state rejoins automatically without operator action.
- RQ-009 Loss of one node, including the leader, keeps the cluster serving once a new leader is elected; requests during the election fail closed.
- RQ-010 Loss of quorum makes the API fail closed with a not-ready error and never serve stale or partial data.
- RQ-011 The leader snapshots the FSM periodically and on log compaction; a node can restore from a snapshot.
- RQ-012 Each node has one data PVC holding FSM state, the Raft log and stable store, and snapshots.
- RQ-013 Peer traffic uses TLS; certificates are provisioned without manual steps and without an optional external dependency.
- RQ-014 `/readyz` reports key, store and Raft state; a cluster status endpoint reports the leader and members without exposing secrets.
- RQ-015 The existing HTTP contract, CLI commands and Argo plugin behavior are unchanged; clients may address any ready node.
- RQ-016 A node and the cluster can be backed up and restored, with a documented and tested drill.
- RQ-017 Every node discovers the current leader dynamically at startup and after every leadership change; no static leader address is configured. Until a leader is known, requests fail closed with a retryable not-ready error and the status endpoint reports no leader.
- RQ-018 Bootstrap establishes membership only; it never designates a leader. Any of the three nodes may become leader, and forwarding always targets the leader discovered at request time, never a cached or configured one.

## Non-Goals

- More than three voting nodes or automatic membership changes.
- Replacing a permanently lost node without restoring its PVC; that is a runbook procedure, not a feature.
- Multi-cluster, cross-region or asymmetric replication.
- Changing the API, CLI or reference grammar.
- Sharding or per-project placement.
- Read replicas with bounded staleness; reads stay linearizable through the leader.
- KMS or key rotation.
- A UI for cluster management.

## Acceptance Criteria

### AC-001 Three nodes form one cluster

- Why this matters: without a stable cluster the rest of the feature is meaningless.
- **Given** a fresh install in three-node mode and no existing data
- **When** the three pods start
- **Then** they converge on one cluster with exactly one leader and two followers
- Evidence: the cluster status endpoint on each pod reports the same members and a single leader.

### AC-002 Writes are replicated through any ready node

- Why this matters: clients use a Service, not a pod address.
- **Given** a three-node cluster and a write sent to a follower's API
- **When** the write completes
- **Then** the leader has applied it and the write returns only after quorum acknowledgement
- Evidence: read the value after stopping the original leader; the new leader returns it.

### AC-003 Leader loss fails over without an operator

- Why this matters: this is the core promise of the feature.
- **Given** a healthy cluster and an existing value
- **When** the leader pod is deleted
- **Then** a new leader is elected within 30 seconds, reads and writes succeed again, and the value is unchanged
- Evidence: cluster status before and after, plus a read and a new write after failover.

### AC-004 A restarted node rejoins automatically

- Why this matters: routine restarts must not need runbooks.
- **Given** a healthy cluster
- **When** a follower is restarted with its PVC intact
- **Then** it rejoins, catches up, and reports ready without manual action
- Evidence: logs and cluster status showing the member back in sync.

### AC-005 Quorum loss fails closed

- Why this matters: serving stale secrets is worse than failing.
- **Given** a healthy cluster
- **When** two of three nodes are stopped
- **Then** the API returns a not-ready error for reads and writes, and no stale value is served
- Evidence: status codes and error codes with the surviving node's logs.

### AC-006 The Raft log and snapshots contain no plaintext

- Why this matters: the log is replicated to disk on every node.
- **Given** a stored value with a unique marker
- **When** the data directory and snapshots of every node are searched
- **Then** the marker appears in none of them
- Evidence: zero matches and a record whose payload is ciphertext.

### AC-007 One keyset is shared by all nodes

- Why this matters: per-node keys would make failover undecryptable.
- **Given** a fresh install
- **When** a value is written on the leader and read from the new leader after failover
- **Then** the value decrypts and the store identifier is identical on every node
- Evidence: successful read after failover and equal store identifiers in the status output.

### AC-008 Snapshot restore

- Why this matters: the log cannot grow forever and a restarted node may need a snapshot.
- **Given** a cluster with enough writes to trigger a snapshot
- **When** the log is compacted and a node restarts
- **Then** it restores from the snapshot and serves the same data
- Evidence: snapshot file present and a read after restart.

### AC-009 Bootstrap is idempotent

- Why this matters: a second bootstrap splits the cluster.
- **Given** an existing three-node cluster
- **When** all pods are restarted, including one with an empty data directory
- **Then** no second cluster is bootstrapped; the empty node joins the existing one or fails visibly
- Evidence: cluster identifiers before and after, and the status of the empty node.

### AC-010 Readiness and status are truthful

- Why this matters: Kubernetes and the Argo plugin need an accurate signal.
- **Given** a cluster in four states: leader, follower, bootstrapping, quorum lost
- **When** `/readyz` and the cluster status endpoint are queried
- **Then** each state is reported distinctly and no secret material is exposed
- Evidence: response bodies for each state.

### AC-011 Peer traffic uses TLS

- Why this matters: replication carries ciphertext but must not be open to the network.
- **Given** a running three-node cluster
- **When** peer connections are inspected or a plaintext Raft client connects to the peer port
- **Then** connections use TLS and a non-TLS handshake is rejected
- Evidence: connection logs and a failed plaintext connection attempt.

### AC-012 Single-node development mode

- Why this matters: compose and local tests must not need a peer network.
- **Given** the development profile with one node
- **When** the backend starts and a value is written and read
- **Then** it behaves as a cluster of one and the CLI/API contract is unchanged
- Evidence: existing CLI transcript against one node plus passing API tests.

### AC-013 Cluster and node restore drill

- Why this matters: backups that were never restored are not backups.
- **Given** a backup of one node's data PVC and the shared key
- **When** the node's PVC is lost and restored from that backup
- **Then** the node rejoins and serves the same data
- Evidence: automated restore test and a manual drill in `kind`.

### AC-014 The public contract is unchanged

- Why this matters: two other features consume this API.
- **Given** the existing CLI, API tests and Argo filter tests
- **When** they run against a cluster address
- **Then** they pass without changes
- Evidence: the existing test suites run unchanged against the replicated backend.

### AC-015 Leader discovery is dynamic

- Why this matters: a hardcoded or cached leader breaks every failover.
- **Given** a three-node cluster where the original leader has been stopped
- **When** a request arrives at any surviving node after the new leader is elected
- **Then** the node forwards to the newly discovered leader, the status endpoint reports it, and no configuration points at the old address
- Evidence: status output before and after, and a write that succeeds through a different node.

### AC-016 Cold start before a leader exists

- Why this matters: a cluster that guesses a leader during startup can serve stale or fail incorrectly.
- **Given** three fresh pods that have not yet elected a leader
- **When** a read or write arrives during that window
- **Then** the request fails with a retryable not-ready error, the status endpoint reports no leader, and nothing is applied locally
- Evidence: status codes, error codes and cluster status during the window.

## Assumptions

- Deployments are single-cluster; all three nodes are in one Kubernetes cluster and one datacenter.
- The cluster address is a Service that may route to any ready pod; clients do not need to know the leader, and an election takes seconds during which requests are allowed to fail closed.
- A permanently lost node is recovered by restoring its PVC from backup; adding a brand-new voter is out of scope.
- Certificates for peer TLS are generated at install time and stored in a Secret or a mounted volume.
- No static leader address exists in configuration, Helm values or the chart; the leader is discovered at runtime.
- The key volume is shared logically: every pod mounts the same keyset, provisioned once per cluster.
- The data directory of a node fits on one PVC; snapshots share it.

## Success Criteria

- SC-001 Leader failover completes within 30 seconds in `kind`, and a read is served within 2 seconds of the new leader reporting ready.
- SC-003 The cluster passes the existing full test suite with no test changes other than the backend address.

## Edge Cases

- Two nodes start with empty state and attempt to bootstrap: exactly one wins and the other joins or fails visibly.
- A node with a corrupted Raft log: it must not silently diverge; it fails readiness and stays out of the cluster.
- A deposed leader still running: it rejects writes instead of applying them locally.
- Snapshot restore on a node whose key differs: it fails closed and never serves undecryptable data.
- All three nodes restart at once: the cluster recovers from persisted state without data loss.
- During an election window, the status endpoint reports no leader and requests are rejected as not-ready; nothing is sent to an assumed leader.
- A cached leader address goes away mid-request: the request fails with a retryable error instead of writing locally.
- PVC full: writes fail closed with a visible error; existing data stays readable.
- A client sends a write during an election: it receives a retryable not-ready error and does not get a success for an unacknowledged write.

## Open Questions

- none

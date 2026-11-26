# Anchor Safe: Raft Replication Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `data-model.md`, `contracts/cluster.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: any AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/store/raft | T1.1, T1.2, T1.3, T1.4, T1.5, T2.1 |
| internal/api | T2.2, T2.3, T2.4 |
| internal/config | T2.5 |
| cmd/ans-backend | T2.5 |
| deploy/helm | T3.1, T3.2, T3.3, T3.4 |
| deploy/compose | T3.4 |
| docs | T3.5, T4.2 |
| test/e2e-kind, test/raft | T4.1, T4.2 |
| Makefile, internal/client | T4.3 |

## Implementation Context

- MVP Goal: three in-process Raft nodes bootstrap, replicate a ciphertext write, survive a leader loss, and fail closed without quorum.
- Acceptance Boundaries: `AC-001`..`AC-007`, `AC-015`, `AC-016` first; packaging and e2e in Phase 3-4.
- Key Rules: commands are deterministic JSON (`init_meta`, `put_project`) with **no clock or randomness**; encrypt before `raft.Apply`; the log and snapshots contain ciphertext only; `store_id`/`cluster_id` are replicated and feed the AAD.
- Leader Rules: no static leader address; discover `raft.Leader()` per request; a non-leader forwards exactly once (never loops); every read calls `VerifyLeader`; no leader or no quorum returns retryable `503 not_ready`.
- Bootstrap Rules: ordinal 0 bootstraps a config containing all three peers only after probing peers for an existing cluster; a peer with state prevents a second bootstrap; `ANS_RAFT_SINGLE=true` bootstraps one node for dev.
- Data/Domain Invariants: `/data/store.db` (FSM), `/data/raft.db` (log/stable), `/data/snapshots/`; one shared keyset mounted read-only; snapshot schema 1.
- Contracts/Protocols: `GET /v1/cluster`, `/readyz` reasons, unchanged `/v1` value API; forwarding preserves method, path, body and `Authorization`.
- Proof Signals: `go test -race ./internal/store/raft/... ./internal/api/...`, in-memory failover tests, a marker grep over all node data dirs, kind e2e output, existing CLI/API/filter suites against a cluster address.
- Out of Scope: membership changes, multi-cluster, migration from single-node, KMS, UI.

## Phase 1: FSM and In-Process Cluster

Goal: make the replicated state machine correct before any networking or packaging.

- [x] T1.1 Define the command set and FSM apply: `init_meta` (store_id, cluster_id) and `put_project` (record, if_revision) with deterministic CAS behavior and typed errors. Touches: internal/store/raft/fsm.go, internal/store/raft/fsm_test.go
      Proof: code internal/store/raft/fsm.go Apply
      Proof: test internal/store/raft/fsm_test.go TestPutProjectCAS
- [x] T1.2 Implement FSM snapshot and restore of meta and projects with schema versioning and ciphertext-only payload. Touches: internal/store/raft/snapshot.go, internal/store/raft/snapshot_test.go
      Proof: code internal/store/raft/snapshot.go Snapshot
      Proof: test internal/store/raft/snapshot_test.go TestSnapshotRoundTrip
- [x] T1.3 Implement the Raft node wrapper: config, TLS listener, `raft-boltdb` log/stable store, file snapshot store, leader/term accessors and `VerifyLeader`. Touches: internal/store/raft/node.go, internal/store/raft/node_test.go
      Proof: code internal/store/raft/node.go New
      Proof: test internal/store/raft/node_test.go TestTLSStreamLayerRejectsPlaintext
- [x] T1.4 Implement the `Store` adapter over the FSM: `StoreID`, `ListProjects`, `GetProject`, `PutProject` with quorum-verified reads and revision CAS. Touches: internal/store/raft/store.go, internal/store/raft/store_test.go
      Proof: code internal/store/raft/store.go PutProject
      Proof: test internal/store/raft/store_test.go TestStoreCRUD
- [x] T1.5 Build the in-memory three-node harness and pass `storetest` plus failover and quorum-loss scenarios against it. Touches: internal/store/raft/cluster_test.go, internal/store/raft/storetest_test.go
      Proof: test internal/store/raft/cluster_test.go TestThreeNodeReplicationAndFailover
      Proof: test internal/store/raft/storetest_test.go TestStoreContract

## Phase 2: API Behavior

Goal: make any ready node a valid entry point and expose cluster state.

- [x] T2.1 Implement bootstrap and join: peer probe before ordinal-0 bootstrap with the full peer set, no second bootstrap, automatic rejoin, and `ANS_RAFT_SINGLE` dev mode. Touches: internal/store/raft/bootstrap.go, internal/store/raft/bootstrap_test.go
      Proof: code internal/store/raft/bootstrap.go BootstrapIfNeeded
      Proof: test internal/store/raft/bootstrap_test.go TestBootstrapIfNeededBootstrapsOnce
- [x] T2.2 Implement the forwarding middleware: non-leaders proxy once to the discovered leader, preserving method, path, body and auth; no leader returns retryable `503 not_ready`. Touches: internal/api/forward.go, internal/api/forward_test.go, internal/api/router.go
      Proof: code internal/api/forward.go forward
      Proof: test internal/api/forward_test.go TestFollowerForwardsToLeader
- [x] T2.3 Make reads leader-verified and map Raft errors to API codes (`not_ready`, `key_unavailable`), with no stale values from a deposed leader. Touches: internal/store/store.go, internal/store/raft/store.go, internal/store/raft/verify_test.go, internal/api/handlers.go
      Proof: code internal/store/raft/store.go mapLeadershipError
      Proof: test internal/store/raft/verify_test.go TestReadsFailWithUnavailableWithoutQuorum
- [x] T2.4 Implement `GET /v1/cluster` and the new readiness reasons (`raft_bootstrapping`, `raft_unavailable`), plus tests for leader, follower, bootstrapping and quorum-lost states. Touches: internal/api/cluster.go, internal/api/cluster_test.go, internal/api/handlers.go, internal/api/ready_test.go, internal/api/errors.go, internal/store/raft/node.go
      Proof: code internal/api/cluster.go cluster
      Proof: test internal/api/cluster_test.go TestClusterEndpointContract
      Proof: test internal/api/ready_test.go TestReadyReportsRaftStates
- [x] T2.5 Wire the backend: Raft flags, TLS paths, `--init-key` mode, node lifecycle and shutdown ordering. Touches: cmd/ans-backend/main.go, internal/config/config.go, internal/config/config_test.go, internal/store/raft/node.go
      Proof: code cmd/ans-backend/main.go startRaft
      Proof: test internal/config/config_test.go TestRaftConfiguration

## Phase 3: Packaging

Goal: one Helm install produces a working three-node cluster with a shared key.

- [x] T3.1 Add the key-provisioning hook Job and its RBAC: generate one keyset into a Secret, then mount it read-only in every pod. Touches: deploy/helm/templates/key-job.yaml, deploy/helm/templates/key-rbac.yaml, deploy/helm/values.yaml
      Proof: code deploy/helm/templates/key-job.yaml
      Proof: code deploy/helm/templates/key-rbac.yaml
- [x] T3.2 Add the peer TLS Secret (CA plus a certificate with all peer SANs) and the volumes/args that mount it. Touches: deploy/helm/templates/peer-tls.yaml, deploy/helm/values.yaml, deploy/backend/Dockerfile, deploy/plugin/Dockerfile
      Proof: code deploy/helm/templates/peer-tls.yaml
      Proof: chore deploy/backend/Dockerfile
- [x] T3.3 Replace the Deployment with a three-replica StatefulSet, headless Service and per-node PVC via `volumeClaimTemplates`; keep readiness and the CMP sidecar patch valid. Touches: deploy/helm/templates/backend-statefulset.yaml, deploy/helm/templates/backend-headless-service.yaml, deploy/helm/templates/_raft.tpl, test/e2e-kind/run.sh
      Proof: code deploy/helm/templates/backend-statefulset.yaml
      Proof: code deploy/helm/templates/backend-headless-service.yaml
- [x] T3.4 Add the single-node profile for compose and local values. Touches: deploy/compose/docker-compose.yml, deploy/helm/values.yaml
      Proof: chore deploy/compose/docker-compose.yml
- [x] T3.5 Document cluster install, failover, bootstrap probe, readiness reasons and the restore procedure. Touches: docs/raft.md, docs/runbook.md, docs/argo.md, README.md
      Proof: docs docs/raft.md
      Proof: docs docs/runbook.md

## Phase 4: Validation

Goal: prove failover, restore and contract compatibility end to end.

- [x] T4.1 Add the kind e2e: three nodes, write via a follower, delete the leader, assert a new leader within 30 s, read the value, and grep all data dirs for the marker. Touches: test/e2e-kind/raft.sh
      Proof: test test/e2e-kind/raft.sh
- [x] T4.2 Add the restore drill: back up a node PVC and key, destroy it, restore, assert rejoin and data; document the manual drill. Touches: test/raft/restore_test.go, docs/runbook.md
      Proof: test test/raft/restore_test.go TestRestoreNodeDataDirectory
      Proof: docs docs/runbook.md
- [x] T4.3 Run the full suite and the existing CLI/API/filter contracts against a cluster address; fix regressions and record evidence. Touches: Makefile
      Proof: chore Makefile

## Acceptance Coverage

- AC-001 -> T1.5, T3.3, T4.1
- AC-002 -> T1.5, T2.2, T4.1
- AC-003 -> T1.5, T2.2, T4.1
- AC-004 -> T1.5, T2.1, T4.1
- AC-005 -> T2.3, T2.4, T4.1
- AC-006 -> T1.1, T1.2
- AC-007 -> T1.1, T3.1, T4.1
- AC-008 -> T1.2, T1.5, T4.2
- AC-009 -> T2.1, T4.1
- AC-010 -> T2.4
- AC-011 -> T1.3, T3.2
- AC-012 -> T2.1, T3.4
- AC-013 -> T3.1, T4.2
- AC-014 -> T4.3
- AC-015 -> T2.2, T2.3, T4.1
- AC-016 -> T2.2, T2.4

## Notes

- Phase 1 must not import `internal/api`; the FSM and node are testable without HTTP.
- The in-memory transport (`raft.InmemTransport`) keeps failover tests fast; the kind e2e covers real networking and TLS.
- The `Store` contract does not change; if a task seems to need a new method, stop and return to the plan.
- `raft.db` and `store.db` live on the same PVC; restore copies the whole directory.

## Converge Follow-ups

- [x] T5.1 Record the dependency lockfile and repository map refresh produced by the Raft work, so trace drift is explained by a declared surface. Touches: REPOSITORY_MAP.md, go.mod, go.sum
      Proof: chore REPOSITORY_MAP.md
      Proof: chore go.mod

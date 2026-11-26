# Anchor Safe: Raft Replication Plan

## Phase Contract

Inputs: `spec.md`, constitution, `secret-core` contract. Outputs: `plan.md`, `data-model.md`, `contracts/cluster.md`. Stop if: spec intent cannot be implemented without inventing requirements — not the case.

## Goal

Replace the single-process store with a three-node Raft cluster behind the existing `Store` contract; the HTTP layer only gains a forwarding middleware and a status endpoint, every node shares one keyset, and the Raft log carries ciphertext only.

## MVP Slice

- Three in-memory Raft nodes in one test process: bootstrap, replicate, fail over, and reject quorum loss (`AC-001`..`AC-005`).
- The chart, TLS and kind e2e follow once the FSM and forwarding are trustworthy.

## First Validation Path

```bash
go test -race ./internal/store/raft/ -run 'TestCluster|TestFailover'
```

## Scope

- Raft node, FSM, snapshot/restore, bootstrap and rejoin, TLS transport.
- Leader discovery, request forwarding, quorum-verified reads.
- Shared keyset provisioning and replicated identity.
- StatefulSet chart with three nodes, headless Service and per-node PVC.
- Cluster status endpoint, readiness semantics, single-node mode.
- Documentation and a kind e2e for failover and restore.

## Performance Budget

- Write p99 < 100 ms including quorum acknowledgement; read p99 < 50 ms including `VerifyLeader`.
- Failover within 30 seconds; snapshot restore under 10 seconds for a 100 MiB FSM.

## Implementation Surfaces

- `internal/store/raft` — new: Raft node, FSM, snapshot store, bootstrap/join, TLS transport, Store adapter.
- `internal/api/forward.go`, `internal/api/cluster.go` — new: leader proxy and `GET /v1/cluster`.
- `internal/api/router.go`, `internal/api/handlers.go` — wiring and leader-aware readiness.
- `cmd/ans-backend/main.go`, `internal/config/config.go` — Raft flags, bootstrap mode, `--init-key`, TLS paths.
- `deploy/helm/` — StatefulSet, headless Service, per-node PVC, key Secret, TLS Secret, init Job, CMP patch.
- `test/raft` — in-memory cluster tests; `test/e2e-kind/raft.sh` — kind failover and restore.
- `docs/raft.md`, `docs/runbook.md`, `README.md` — cluster operations.

## Bootstrapping Surfaces

- No Raft package exists; `internal/store/raft` is new and must not import `internal/api`.
- The chart changes from Deployment to StatefulSet and gains a key-provisioning hook Job; the CMP sidecar patch stays valid.

## Architecture Impact

- One process per node now hosts an HTTP API, a Raft node and an FSM; the API stays stateless apart from forwarding.
- A client may hit any pod; non-leaders proxy to the leader, so the Service needs no leader selector.
- The persisted layout gains `raft.db` and snapshots on the same PVC; the public API gains only `/v1/cluster`.

## Acceptance Approach

- AC-001 -> in-memory three-node cluster; assert one leader and two followers; surfaces `store/raft`.
- AC-002 -> write via a follower, stop the old leader, read from the new one.
- AC-003 -> kind e2e deletes the leader pod; assert a new leader within 30 s and a successful write.
- AC-004 -> restart a follower in-process; assert rejoin and catch-up via applied index.
- AC-005 -> stop two nodes; API returns 503 `not_ready` for reads and writes.
- AC-006 -> write a marker, grep every data directory and snapshot; surfaces FSM and log commands.
- AC-007 -> init Job plus failover read; assert equal `store_id` from `/v1/cluster`.
- AC-008 -> force a snapshot, restart a node, assert restore and a successful read.
- AC-009 -> bootstrap twice; assert one cluster ID and no second bootstrap.
- AC-010 -> status/ready bodies for leader, follower, bootstrapping and quorum-lost states.
- AC-011 -> plaintext client to the peer port is rejected; TLS handshake succeeds.
- AC-012 -> compose single-node: existing CLI transcript passes.
- AC-013 -> restore a node PVC from a copy; assert rejoin and data; automated test.
- AC-014 -> existing CLI, API and filter suites run unchanged against a cluster address.
- AC-015 -> kill the leader, assert forwarding targets the new leader without config changes.
- AC-016 -> requests before the first election return a retryable not-ready with no leader reported.

## Data and Contracts

- `data-model.md` required: replicated `meta`, Raft log/stable files, snapshot format, FSM commands.
- `contracts/cluster.md` required: `GET /v1/cluster` request/response and error rules.
- Existing HTTP and `Store` contracts are unchanged; the adapter adds no visible methods.

## Implementation Strategy

- DEC-001 hashicorp/raft with raft-boltdb and the existing bbolt FSM
  Why: mature consensus in pure Go; the FSM reuses the record format and `storetest` contract.
  Tradeoff: glue code for bootstrap, snapshots and leadership; the log is a second bbolt file.
  Affects: `internal/store/raft`.
  Validation: AC-001..AC-005, AC-008.

- DEC-002 One keyset per cluster provisioned by a Helm hook Job into a Secret
  Why: three nodes must decrypt the same data; per-node volumes would diverge on failover.
  Tradeoff: the backend gains a `--init-key` mode and the Job needs create/update on one Secret.
  Affects: `cmd/ans-backend`, `deploy/helm`, `internal/crypto`.
  Validation: AC-007.

- DEC-003 Replicated store and cluster identity through the FSM
  Why: the AAD contains the store ID; a per-node ID would make a different node's writes undecryptable.
  Tradeoff: the bbolt adapter no longer generates the ID locally; an `init_meta` command runs once.
  Affects: `internal/store/raft`, `internal/model`, `data-model.md`.
  Validation: AC-007.

- DEC-004 HTTP forwarding middleware instead of leader-only readiness
  Why: the Service can route to any ready pod; forwarding keeps followers as endpoints and preserves the API contract.
  Tradeoff: one extra hop for non-leader traffic; the proxy must preserve method, body and auth and must not loop.
  Affects: `internal/api/forward.go`, `cmd/ans-backend`.
  Validation: AC-002, AC-015, AC-016.

- DEC-005 Per-read `VerifyLeader` instead of cached leases
  Why: a deposed leader must never return stale secrets, and caching a lease weakens exactly that guarantee.
  Tradeoff: one quorum check per read; acceptable at secret-store volume.
  Affects: `internal/store/raft`, `internal/api`.
  Validation: AC-005, AC-015.

- DEC-006 Encrypt before `raft.Apply` with ciphertext-only commands
  Why: identical commands on every node must produce identical state; random nonces would diverge.
  Tradeoff: the leader decrypts, modifies and re-encrypts before proposing; followers never see plaintext.
  Affects: `internal/store/raft`, `internal/api/handlers.go`.
  Validation: AC-006.

- DEC-007 Typed JSON commands and snapshot payload
  Why: a small closed command set keeps the FSM auditable and the snapshot portable.
  Tradeoff: command versioning becomes necessary; unknown commands fail the node visibly.
  Affects: `internal/store/raft`.
  Validation: AC-002, AC-008.

- DEC-008 Bootstrap from ordinal 0 with a full peer set, guarded by a peer probe
  Why: static peers avoid AddVoter and auto-join; the probe prevents a second cluster when pod 0 lost its PVC.
  Tradeoff: bootstrap depends on peer reachability; a cold start with all peers down waits instead of forking.
  Affects: `internal/store/raft`, `deploy/helm`.
  Validation: AC-001, AC-009, AC-016.

- DEC-009 One server certificate with all peer SANs from a chart-generated CA
  Why: a shared cert on all three pods is simple, has no external dependency and satisfies peer TLS.
  Tradeoff: all pods share one key pair; rotating it requires a restart and re-issued Secret.
  Affects: `deploy/helm`, `internal/store/raft` (TLS config).
  Validation: AC-011.

- DEC-010 Ready means "can serve or forward"; no-leader returns a retryable 503
  Why: keeping followers in the Service avoids connection failures and lets the API return a structured retryable error.
  Tradeoff: readiness alone is not enough for clients; they must treat `no_leader` as retryable.
  Affects: `internal/api`, `contracts/cluster.md`.
  Validation: AC-010, AC-016.

- DEC-011 Single-node mode behind an explicit flag
  Why: compose, unit tests and local development must not require peers.
  Tradeoff: a second bootstrap path that must never be enabled in production.
  Affects: `internal/store/raft`, `cmd/ans-backend`, `deploy/compose`.
  Validation: AC-012.

- DEC-012 Chart becomes a three-replica StatefulSet with per-node PVCs
  Why: Raft needs stable identities and durable per-node state.
  Tradeoff: upgrades use `OnDelete`/ordered rollout; the CMP sidecar patch must keep working.
  Affects: `deploy/helm`.
  Validation: AC-001, AC-003, AC-004.


## Incremental Delivery

### MVP (First Value)

- FSM + in-memory cluster + forwarding + VerifyLeader; covers AC-001..AC-007, AC-015, AC-016.
- Readiness and status endpoint cover AC-010.

### Iterative Expansion

1. Snapshot/restore and bootstrap probe -> AC-008, AC-009.
2. TLS transport and single-node mode -> AC-011, AC-012.
3. Chart rework, init Job, kind e2e and restore drill -> AC-003, AC-013, AC-014.

## Sequencing Notes

- FSM and command format before networking: a wrong FSM is unfixable once logs exist.
- Forwarding and VerifyLeader before the chart: the API behavior is testable with in-memory nodes.
- Shared key provisioning before the first three-node install; without it failover fails decryption.
- TLS last among the data-path items; it does not change semantics.

## Risks

- Split brain if a fresh pod 0 bootstraps while two peers hold state — peer probe before bootstrap, and bootstrap only when no peer reports a cluster.
- Non-deterministic FSM from clock or randomness — all data in commands, no time in apply.
- A deposed leader serving stale reads — VerifyLeader on every read; quorum loss returns 503.
- Forwarding loops or stale leader addresses — forward only once, resolve the leader per request, never cache.
- Shared TLS key across pods — accepted trust domain; rotation documented.
- Raft log growth on the PVC — snapshot thresholds and log compaction tuned in the chart.

## Rollout and Compatibility

- Greenfield cluster install; no in-place upgrade from the single-node chart.
- API additive only; monitor cluster status, apply latency, leader changes and snapshot age.

## Validation

- `go test -race ./internal/store/raft/... ./internal/api/...`: bootstrap, replicate, failover, quorum loss, snapshot, rejoin, forwarding, readiness and `/v1/cluster`.
- `test/e2e-kind/raft.sh`: delete the leader, assert failover and a read; grep logs and disks for a marker.
- Existing CLI/API/filter suites run against a cluster address.
- Covers AC-001..AC-016 and DEC-001..DEC-012.

## Constitution Compliance

- No conflicts. Three voting nodes, ciphertext-only log, encrypt-before-apply, TLS peer transport, replicated identity and a tested restore drill are all implemented as required.

# Raft Replication

Anchor Safe can run as a three-node Raft cluster. Every node hosts the API, a Raft instance and the FSM; a client may address any ready node, and followers forward to the current leader.

## Topology

| Object | Purpose |
|---|---|
| StatefulSet `ans-anchor-safe` (3 pods) | stable identities `-0`, `-1`, `-2`; one PVC per pod |
| Headless Service `ans-anchor-safe-headless` | peer DNS for Raft and the bootstrap probe |
| Service `ans-anchor-safe` | client entry point; routes to any ready pod |
| Secret `ans-anchor-safe-key` | the single Tink keyset shared by all nodes |
| Secret `ans-anchor-safe-peer-tls` | CA and one certificate with all peer SANs |
| Secret `ans-anchor-safe-token` | bearer token for API clients |
| Job `ans-anchor-safe-drop-anchor` | pre-install hook that provisions the key once |

Each node stores `store.db` (FSM), `raft.db` (log and stable store) and `snapshots/` on its PVC.

## Install

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.7.0 \
  -n argocd \
  --set argocd.enabled=true
```

The chart defaults to the public `ghcr.io/anchor-safe` images, so no registry
login is required. See [docs/release.md](release.md) for image and chart
publishing.

The pre-install Job generates a keyset and publishes it as `ans-anchor-safe-key`. If the Secret already exists the Job leaves it untouched, so a Helm upgrade cannot regenerate the key. The backend mounts the Secret into an init container which copies it to `0600` in the pod; the main container never sees a group-readable key.

Install into the Argo CD namespace when `argocd.enabled=true`, so the CMP sidecar can read the token Secret.

## Bootstrap and peer discovery

- Every pod with no existing state participates in automatic bootstrap. It probes every other voter's `GET /v1/cluster`.
- If any reachable peer already reports a cluster ID, no bootstrap happens; the pod waits to join the existing cluster.
- Bootstrap is deferred while any configured voter is unreachable. When all voters answer with an empty cluster ID, only the voter with the lowest ID creates the three-voter configuration; the others wait to be contacted.
- `--raft-bootstrap` is a recovery-only override that forces this node to be the candidate; it still waits for all peers and never creates a second cluster. Use it on one node only, with the others stopped.
- After bootstrap the leader applies `init_meta` once. `store_id` and `cluster_id` are replicated and identical on all nodes; they participate in the encryption AAD.
- A restarted node with state never bootstraps; it catches up automatically.

`ANS_RAFT_SINGLE=true` (or `--raft-single`) bootstraps a one-node cluster for compose and tests.

## Leadership and forwarding

- No static leader address exists. Each request resolves `raft.Leader()` at that moment.
- A non-leader forwards the request once, preserving method, path, body and `Authorization`, and marks it with `X-Ans-Forwarded`.
- A forwarded request that reaches another non-leader is rejected with `503 not_ready` — forwarding never loops.
- Reads on the leader run `VerifyLeader` (a quorum check) and a per-term barrier before returning data, so a deposed or newly elected leader cannot serve stale or intermediate replay state.
- During an election, requests fail with a retryable `503 not_ready`.

## Readiness and status

| Endpoint | Meaning |
|---|---|
| `/healthz` | process alive |
| `/readyz` | `ready`, or `key_missing`, `raft_bootstrapping`, `raft_unavailable`, `store_unavailable` |
| `/v1/cluster` | `cluster_id`, `store_id`, `leader` (or `null`), `term`, `applied_index`, members |
| `/v1/cluster/node` | local node `id`, `state`, `leader`, `term`, `last_log_index`, `applied_index`, `last_contact`; admin-only and never forwarded |
| `/v1/cluster/health` | leader-probed member rows with `reachable`, `ready`, `ready_reason`, `applied_index`, `lag`, `last_contact` and `error`; admin-only and leader-forwarded |

### Node health

- `GET /v1/cluster/health` runs only on the leader. It reads its own `raft.Stats()`, then probes every member's `GET /v1/cluster/node` and `/readyz` in parallel with a 1.5s timeout each.
- Probe addresses come from `--raft-peers` and `--raft-probe-urls`; no request input becomes a probe target. `/readyz` is read at the root even when `basePath` moves `/v1`.
- `quorum` is the leader's own `VerifyLeader` result, not a count of HTTP answers. `lag` is `leader_applied_index - member.applied_index`; it is omitted when the member did not answer.
- A failing member is a row error (`reachable:false` plus `error`), never a failed request. A voter added at runtime has no persisted API URL and is reported with an explicit missing-URL error until it is configured.
- `last_contact` is the raw `raft.Stats()` value. Its meaning depends on the Raft role and library version; hashicorp/raft does not expose per-peer contact times, so treat it as a hint, not a per-member liveness SLA.
- Kubernetes pod health (restarts, OOM, node pressure) stays in Prometheus/kubectl; this endpoint only checks the API, readiness and applied index.

Followers stay ready: they can forward. `no_leader` is not a readiness reason; it is a retryable API error, so the Service keeps all endpoints.

## Failure behavior

| Failure | Behavior |
|---|---|
| one follower down | no client impact |
| leader down | new leader within the election timeout; requests during the window fail closed |
| quorum lost (2 of 3) | reads and writes return `503 not_ready`; no stale data |
| node restart with PVC | automatic rejoin |
| node PVC lost | restore from a volume snapshot or replace the voter (see the runbook) |
| key Secret lost | data is unrecoverable; restore the key backup |

## Backups and restore

- Back up the key Secret separately from the node PVCs.
- A node with an intact PVC rejoins by itself. A lost PVC can be recreated from a volume snapshot, or replaced as a voter (see below).
- With S3 backups enabled, the leader uploads the same logical document used by Raft snapshots.
- **Full-cluster restore:** the chart's opt-in `restore.enabled` init container imports one snapshot into every fresh pod (`ans-backend restore --raft`), then the normal bootstrap forms the cluster. Existing `store.db` files are never overwritten.
- The logical `store_id` and `cluster_id` are preserved by the snapshot; `raft.db`, the term and the member list are new. `/v1/cluster` shows the logical IDs and the current members.
- Drills: `test/raft/restore_test.go`, `test/raft/dr_test.go`, `internal/store/raft/dr_test.go`, `internal/restore`, and the runbook.

## Membership operations

Membership is changed only by an administrator, through the API or `ans cluster`; there is no UI.

```bash
ans --backend ... --token ... cluster status
ans --backend ... --token ... cluster add-voter --id <id> --address <host:port> [--api-url <url>]
ans --backend ... --token ... cluster remove-voter --id <id> --dead
ans --backend ... --token ... cluster transfer-leader --id <id>
```

| Rule | Behavior |
|---|---|
| role | admin/root only; viewers and editors get `403 forbidden` |
| leadership | follower calls forward to the leader; no leader gives `503 not_ready` |
| removal | requires `dead` confirmation; refuses the last voter and any change below two voters |
| leader | removing the current leader is refused; transfer first |
| duplicates | duplicate ID or address and a fourth voter are refused with `409 conflict` |
| catch-up | `add-voter` commits the configuration; `--api-url` bounds the wait and reports `catching up` until the member is current |

`api_url` is restricted to the same host as the voter's Raft address so the admin token is never sent to an arbitrary endpoint.

## Limitations

- Only three voting nodes; adding or removing voters is a manual admin operation.
- A permanently lost node is replaced either by restoring its PVC or by removing and re-adding that voter.
- Logical-snapshot restore does not carry `raft.db` or membership; the full-cluster path seeds all three nodes before bootstrap.
- No migration from a single-node bbolt store; three-node installs start empty.
- Peer certificates are shared by all pods; rotation requires deleting the Secret and rolling the StatefulSet.

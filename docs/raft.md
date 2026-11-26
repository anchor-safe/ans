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
| Job `ans-anchor-safe-keygen` | pre-install hook that provisions the key once |

Each node stores `store.db` (FSM), `raft.db` (log and stable store) and `snapshots/` on its PVC.

## Install

```bash
helm upgrade --install ans deploy/helm -n argocd \
  --set image.repository=registry.example.com/anchor-safe/ans-backend \
  --set argocd.enabled=true \
  --set argocd.pluginImage.repository=registry.example.com/anchor-safe/ans-plugin
```

The pre-install Job generates a keyset and publishes it as `ans-anchor-safe-key`. If the Secret already exists the Job leaves it untouched, so a Helm upgrade cannot regenerate the key. The backend mounts the Secret into an init container which copies it to `0600` in the pod; the main container never sees a group-readable key.

Install into the Argo CD namespace when `argocd.enabled=true`, so the CMP sidecar can read the token Secret.

## Bootstrap and peer discovery

- Pod `-0` may bootstrap. Before doing so it probes every peer's `GET /v1/cluster`.
- If any reachable peer already reports a cluster ID, no bootstrap happens; the pod joins the existing cluster.
- If no peer is reachable, bootstrap is deferred and retried; the pod never guesses.
- After bootstrap the leader applies `init_meta` once. `store_id` and `cluster_id` are replicated and identical on all nodes; they participate in the encryption AAD.
- A restarted node with state never bootstraps; it catches up automatically.

`ANS_RAFT_SINGLE=true` (or `--raft-single`) bootstraps a one-node cluster for compose and tests.

## Leadership and forwarding

- No static leader address exists. Each request resolves `raft.Leader()` at that moment.
- A non-leader forwards the request once, preserving method, path, body and `Authorization`, and marks it with `X-Ans-Forwarded`.
- A forwarded request that reaches another non-leader is rejected with `503 not_ready` — forwarding never loops.
- Reads on the leader run `VerifyLeader` (a quorum check) before returning data, so a deposed leader cannot serve stale secrets.
- During an election, requests fail with a retryable `503 not_ready`.

## Readiness and status

| Endpoint | Meaning |
|---|---|
| `/healthz` | process alive |
| `/readyz` | `ready`, or `key_missing`, `raft_bootstrapping`, `raft_unavailable`, `store_unavailable` |
| `/v1/cluster` | `cluster_id`, `store_id`, `leader` (or `null`), `term`, `applied_index`, members |

Followers stay ready: they can forward. `no_leader` is not a readiness reason; it is a retryable API error, so the Service keeps all endpoints.

## Failure behavior

| Failure | Behavior |
|---|---|
| one follower down | no client impact |
| leader down | new leader within the election timeout; requests during the window fail closed |
| quorum lost (2 of 3) | reads and writes return `503 not_ready`; no stale data |
| node restart with PVC | automatic rejoin |
| node PVC lost | restore from backup (see the runbook) |
| key Secret lost | data is unrecoverable; restore the key backup |

## Backups and restore

- Back up the key Secret separately from the node PVCs.
- A node is restored by recreating its PVC from a snapshot of the same node, then starting the pod; it rejoins and catches up.
- A whole-cluster restore uses the same key plus one node's PVC (or all three).
- With S3 backups enabled, the leader uploads the same logical document used by Raft snapshots. `ans-backend restore --raft` writes a fresh FSM `store.db`; start it as a single-node cluster and rebuild peers manually. This does not restore membership automatically.
- The drill is covered by `test/raft/restore_test.go`, `internal/restore`, and the runbook.

## Limitations

- Only three voting nodes; adding or removing voters is not automated.
- A permanently lost node is replaced by restoring its PVC, not by adding a new voter.
- No migration from a single-node bbolt store; three-node installs start empty.
- Peer certificates are shared by all pods; rotation requires deleting the Secret and rolling the StatefulSet.

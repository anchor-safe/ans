# internal/store/raft — replicated store

## Purpose

Implements `store.Store` on top of a three-node Raft group. The FSM persists ciphertext records in bbolt; the Raft log carries only already-encrypted commands. The package owns consensus, leadership, bootstrap and snapshots, and nothing about HTTP.

## Responsibilities

- Owns: command set (`init_meta`, `put_project`, `delete_project`, `put_app_refs`, `delete_app_refs`, identity commands, user/session commands), deterministic apply, CAS by revision, FSM snapshots, the Raft node wrapper, TLS peer transport, bootstrap/join, `Status()`.
- Does not own: encryption, the API, forwarding between nodes, key provisioning. The API forwards non-leader requests before calling this store.

## How it works

- `FSM` applies JSON commands into buckets `meta`, `projects`, identity buckets, and the user/username/identity-link/session buckets of `store.db`; `init_meta` writes the replicated store/cluster identity once and rejects a mismatch. Project records hold schema-4 index ciphertext, including environment metadata; secrets live under `project/<id>` records with the environment in their AAD.
- `put_project` is an index CAS plus secret puts/deletes in one bbolt transaction; `delete_project` removes the index and every `project/` secret. Outcomes go in `ApplyResult.Code`, not in a Raft error.
- The same commands may carry one audit event; it is appended in the same FSM
  transaction, so an audit failure rolls the data change back.
- `put_app_refs`/`delete_app_refs` update the app/field reference buckets deterministically; `append_audit` keeps refresh results value-free.
- `Snapshot`/`Restore` serialize `meta`, identities, users, sessions, indexes, secret records and application refs as snapshot schema 4 JSON; restore replaces the whole state. S3 backups use `ExportDocument`, which includes users but deliberately excludes sessions. Snapshot export streams from one read transaction, and `Restore` validates the document before applying it.
- `Node` wraps `hashicorp/raft`: `raft.db` (log and stable store via `raft-boltdb/v2`), a file snapshot store under `snapshots/`, and a TLS or plain TCP stream layer. Tests inject `InmemTransport` and in-memory stores. Raft log lines go through an `slog` writer instead of `io.Discard`; command payloads are never logged. The stream layer advertises its configured DNS name, not the resolved IP, so the leader address used for HTTP forwarding survives pod IP changes.
- `BootstrapIfNeeded` bootstraps at most once and automatically: skipped when local state exists; with peers configured, every voter must be reachable and none may already own a cluster, then the lowest voter ID creates the configuration. `Force` (`--raft-bootstrap`) is recovery-only; single-node mode is for dev.
- Membership methods (`AddVoter`, `RemoveVoter`, `TransferLeader`, `WaitForVoter`) are leader-only, enforce the three-voter and minimum-two rules, refuse leader removal without transfer, and expose a bounded catch-up probe.
- `Store` exposes the contract: `ListProjects` and `ReadProject` run `VerifyLeader` once, then a per-term `WaitLeaderApplied` barrier; `ReadProject` provides a callback-scoped reader; `PutProject` (index + secret puts/deletes) and `DeleteProject` propose through `raft.Apply`.
- `Status()` returns identity, leader, term, applied index and members for `/v1/cluster`.

## Key files

- `internal/store/raft/fsm.go` — commands, apply, meta, CAS, read helpers.
- `internal/store/raft/snapshot.go` — export, persist, restore.
- `internal/store/raft/node.go` — Raft wrapper, stream layer, ownership, `Status`, `InitMeta`.
- `internal/store/raft/bootstrap.go` — automatic bootstrap from the peer list, deterministic candidate, peer probe contract.
- `internal/store/raft/membership.go` — guarded add/remove/transfer and bounded catch-up.
- `internal/store/raft/store.go` — `store.Store` adapter and error mapping.

## Public contracts

- `store.Store` unchanged; leadership failures surface as `store.ErrUnavailable`, missing identity as `store.ErrNotInitialized`.
- `Node.Status()` feeds `api.ClusterInfo` in `cmd/ans-backend`; `Node.InitMeta` is the only way to create identity from outside.
- `Options` injection points: `Transport`, `LogStore`, `StableStore`, `SnapshotStore`, `FSM`, `Timeouts`.
- Persisted layout per node: `store.db`, `raft.db`, `snapshots/`.

## Dependencies

`hashicorp/raft`, `raft-boltdb/v2`, `go.etcd.io/bbolt`, `internal/model`, `internal/store`.

## Consumed by

`cmd/ans-backend` (wiring, bootstrap probe, adapters), `internal/api` through `store.Store` and the cluster adapter, `test/raft` (restore drill).

## Gotchas

- The FSM must stay deterministic: no clock, no randomness; encrypt before `raft.Apply` so every node applies identical bytes.
- Never put plaintext in commands or snapshots; the log is replicated to every node's disk.
- Reads on a non-leader fail with `ErrUnavailable`; forwarding is the API's job, not this package's.
- A new or restarted leader can briefly expose an intermediate replay state; `WaitLeaderApplied` inserts one barrier in the leader's term before reads.
- A fresh node bootstraps only when every configured voter is reachable and none reports a cluster; the lowest voter ID creates the configuration. A node with existing `raft.db` never bootstraps.
- Never resolve the advertise address once: Raft publishes it as the leader address and the API forwards HTTP to it. A DNS race during a StatefulSet rollout can otherwise pin the previous pod IP and make every follower return `503`.
- `--raft-bootstrap` / `Force` is recovery-only: use it on one node, with the others stopped, or two candidates can race.
- `New` closes only the resources it created; injected transports and stores belong to the caller.
- A restored node with existing state must never bootstrap; `HasExistingState` guards this.
- Snapshot schema 4 is required; restore rejects schema 1–3 and any unknown schema.
- `Restore` validates the backup document before applying it; an invalid document
  leaves the previous FSM state unchanged.

# Anchor Safe: Raft Replication Data Model

## Scope

- Related acceptance IDs: `AC-001`, `AC-002`, `AC-006`, `AC-007`, `AC-008`, `AC-009`
- Related decision IDs: `DEC-002`, `DEC-003`, `DEC-006`, `DEC-007`, `DEC-008`
- Status: `changed`
- The `Record`/`Document` format is unchanged; what changes is where the identity lives and how state is replicated.

## Entities

### DM-001 Replicated Meta

- Purpose: hold identities that must be identical on every node and participate in the AAD.
- Source of truth: replicated through `init_meta`; persisted in the FSM bbolt bucket `meta`.
- Invariants: created exactly once by the leader at cluster bootstrap; never regenerated; identical on all nodes.
- Related acceptance IDs: `AC-007`, `AC-009`
- Related decision IDs: `DEC-003`
- Fields:
  - `store_id` - UUID string, required, immutable, also present in the AAD.
  - `cluster_id` - UUID string, required, immutable; differs between independent clusters.
  - `schema_version` - integer as text, required; `1`.
- Lifecycle:
  - created by the first applied `init_meta` command after bootstrap.
  - never updated; a mismatched value on a joining node fails startup visibly.
- Failure or consistency notes:
  - a node with state but no meta, or a different meta, must not serve reads or writes.

### DM-002 Project Record (replicated)

- Purpose: the persisted ciphertext record; unchanged from `secret-core`.
- Source of truth: FSM bbolt bucket `projects`, replicated through `put_project` commands.
- Invariants: one record per project; `revision` matches the encrypted document; ciphertext only.
- Related acceptance IDs: `AC-002`, `AC-006`, `AC-008`
- Related decision IDs: `DEC-006`, `DEC-007`
- Fields:
  - `v` - integer, required; `1`.
  - `alg` - string, required; `TINK_AES256_GCM`.
  - `revision` - unsigned integer, required; monotonic.
  - `ciphertext` - base64 string, required.
- Lifecycle:
  - created and updated only through Raft apply; removed only by a future project-delete command (out of scope).
- Failure or consistency notes:
  - the same command applied twice must produce the same state; no clock or randomness in the FSM.

### DM-003 Raft Command

- Purpose: the replicated unit of change.
- Source of truth: the Raft log; never written by the FSM.
- Invariants: deterministic; contains no plaintext; versioned by `op`.
- Related acceptance IDs: `AC-002`, `AC-006`
- Related decision IDs: `DEC-006`, `DEC-007`
- Fields:
  - `op` - `"init_meta"` or `"put_project"`.
  - `init_meta`: `store_id`, `cluster_id`, `schema_version`.
  - `put_project`: `project`, `record` (DM-002), `if_revision` (compare-and-swap).
- Lifecycle:
  - appended by the leader after encryption; applied on every node in log order.
- Failure or consistency notes:
  - an unknown `op` or a malformed payload fails the node visibly; it must not be skipped silently.

### DM-004 FSM Snapshot

- Purpose: bound log growth and let a node catch up from a compacted state.
- Source of truth: the leader's snapshot, transferred to followers by Raft.
- Invariants: contains ciphertext only; includes `meta` and all projects; versioned.
- Related acceptance IDs: `AC-008`
- Related decision IDs: `DEC-007`
- Fields:
  - `schema` - `1`.
  - `meta` - `store_id`, `cluster_id`, `schema_version`.
  - `projects` - map of project name to DM-002.
- Lifecycle:
  - created on snapshot threshold or interval; restored on startup when the log is shorter than the snapshot.
- Failure or consistency notes:
  - a snapshot with a different `store_id` than the node's key domain must fail closed.

### DM-005 Node Data Layout

- Purpose: define what lives on the node PVC.
- Source of truth: the mounted data volume.
- Invariants: stable paths across restarts; one PVC per node; no plaintext.
- Related acceptance IDs: `AC-004`, `AC-008`, `AC-013`
- Related decision IDs: `DEC-001`, `DEC-012`
- Paths:
  - `/data/store.db` - FSM bbolt database.
  - `/data/raft.db` - Raft log and stable store.
  - `/data/snapshots/` - Raft file snapshot store.
  - `/keys/master.key` - shared keyset mounted from a Secret (read-only).
- Lifecycle:
  - created on first start; persists for the node's lifetime; restored from backup on replacement.
- Failure or consistency notes:
  - restoring only `raft.db` without `store.db` (or vice versa) leaves the node inconsistent; the restore procedure copies the whole directory.

## Relationships

- `DM-001 -> DM-002`: one meta per cluster, many projects.
- `DM-003 -> DM-002`: `put_project` produces or updates one record.
- `DM-004 -> DM-001, DM-002`: a snapshot captures both.
- `DM-005 -> all`: the PVC holds the FSM, log and snapshots.

## Derived Rules

- The AAD continues to be `ans:v1|<store_id>|<project>|<revision>`; `store_id` comes from DM-001, not from a local file.
- A write is acknowledged only after quorum apply; the record returned to the client is the one in the command.
- Applying the same log twice yields identical state; no command contains a timestamp or random value.
- Snapshot restore rebuilds `meta` and `projects` before serving traffic.

## State Transitions

- Fresh node, no state, no peers with a cluster: ordinal 0 bootstraps with the full peer set; others wait.
- Fresh node, no state, peer reports a cluster: it does not bootstrap; it receives the log/snapshot.
- Existing node: starts from its persisted log and snapshot; rejoin is automatic.
- Leader loss: a new leader is elected; no data transition, only leadership.
- Quorum loss: no transitions occur; requests fail closed.

## Out of Scope

- Adding or removing voters after bootstrap.
- Sharding or per-project placement.
- Migrating a single-node bbolt file into a cluster.
- Key rotation and KMS.
- Per-node keys or per-node store IDs.

## Persistence Notes

- The Raft log and the FSM are separate bbolt files on the same PVC.
- Snapshot files are managed by the Raft file snapshot store; retention is capped by configuration.
- The node fails readiness if `store.db` and `raft.db` disagree about applied state.

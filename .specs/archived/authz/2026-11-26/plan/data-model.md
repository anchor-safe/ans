# Anchor Safe: Scoped Token Authorization Data Model

## Scope

- Related acceptance IDs: `AC-001`, `AC-006`, `AC-012`, `AC-013`
- Related decision IDs: `DEC-001`, `DEC-002`, `DEC-003`, `DEC-005`
- Status: `changed`
- Project records are unchanged; this feature adds replicated identity state and a snapshot schema bump.

## Entities

### DM-001 Identity (persisted, replicated)

- Purpose: map a token hash to a caller and its permissions.
- Source of truth: replicated state (Raft FSM) or the local bbolt store in single-node mode.
- Invariants: `id` immutable and unique; `token_hash` unique; only a hash is stored; roles limited to the enum.
- Related acceptance IDs: `AC-003`, `AC-006`, `AC-012`
- Related decision IDs: `DEC-002`, `DEC-005`
- Fields:
  - `id` - random string, required, immutable; used in URLs and audit.
  - `name` - operator label, required, mutable, not unique.
  - `admin` - boolean, required; grants the global admin role.
  - `bindings` - object `project -> role`, optional; role is `viewer` or `editor`.
  - `token_hash` - lower-case hex SHA-256 of the token secret; required, unique.
  - `created_at` - RFC 3339 timestamp carried by the command, not read from the FSM clock.
- Lifecycle:
  - created by an admin through `POST /v1/identities`, token returned once.
  - updated by `PUT /v1/identities/{id}` (name, admin, bindings); the token is unchanged.
  - removed by `DELETE`; the token stops authenticating immediately.
- Failure or consistency notes:
  - an identity with no bindings and no admin flag authenticates but sees nothing.
  - a hash collision is treated as an error, never as an update to another identity.

### DM-002 Binding

- Purpose: one project-scoped role inside an identity.
- Source of truth: `DM-001.bindings`.
- Invariants: `project` matches the project-name grammar; role is `viewer` or `editor`; no inheritance between projects.
- Related acceptance IDs: `AC-003`, `AC-004`
- Related decision IDs: `DEC-004`
- Fields:
  - `project` - string, required.
  - `role` - `viewer` | `editor`, required.
- Lifecycle:
  - added, changed or removed only through an identity update.
- Failure or consistency notes:
  - a binding to a project that does not exist yet is valid and applies when the project appears.
  - duplicate project keys are rejected at the API boundary.

### DM-003 Root Credential (not persisted)

- Purpose: break-glass admin that cannot be locked out.
- Source of truth: process configuration (`--token` / `ANS_TOKEN`).
- Invariants: never stored in the identity registry, never returned by any endpoint, cannot be revoked through the API.
- Related acceptance IDs: `AC-001`
- Related decision IDs: `DEC-001`
- Fields:
  - token secret, minimum length enforced by config.
- Lifecycle:
  - set at process start; changing it requires a restart.
- Failure or consistency notes:
  - rotating the root does not affect scoped identities; the old root stops authenticating.

### DM-004 Snapshot (persisted, replicated)

- Purpose: bound Raft log growth while preserving access rules.
- Source of truth: leader snapshot, transferred to followers.
- Invariants: contains identities in addition to meta and projects; versioned.
- Related acceptance IDs: `AC-012`
- Related decision IDs: `DEC-002`
- Fields:
  - `schema` - `2` for new snapshots; `1` accepted on restore with an empty identity set.
  - `meta`, `projects`, `identities`.
- Lifecycle:
  - written on snapshot threshold or interval; restored on startup or catch-up.
- Failure or consistency notes:
  - restoring schema 1 must leave access intact through the root credential only.

## Commands

- `put_identity`: `id`, `name`, `admin`, `bindings`, `token_hash`, `created_at`. Insert or replace by `id`; a conflicting hash for a different id is rejected.
- `delete_identity`: `id`. Missing id is a no-op result with a not-found code.
- Both commands are deterministic; timestamps and secrets are computed before `Apply` and travel in the command.

## Relationships

- `DM-001 -> DM-002`: one identity, zero or more bindings.
- `DM-003 -> all`: the root bypasses bindings.
- `DM-004 -> DM-001, DM-002`: snapshots carry the registry.

## Derived Rules

- Effective role for (identity, project): root or `admin` -> full; binding `editor` -> editor and viewer; binding `viewer` -> viewer; otherwise none.
- `viewer` allows list, read and reveal; `editor` adds write and delete; `admin` adds identity management and access to unbound projects.
- Project listing returns the union of bound projects; admins and root see all.
- Resolve is permitted only when every reference's project has at least `viewer`.

## State Transitions

- Absent -> created: admin creates an identity with a generated token.
- Created -> updated: name, admin flag or bindings change; the token secret does not.
- Created -> revoked: delete; authentication fails from the next request.
- Rotated: create a new identity and revoke the old one; no token value is ever re-readable.

## Out of Scope

- Per-field permissions, groups, inherited roles.
- Token expiry, rotation schedules, usage counters.
- OIDC or directory-backed identities.
- Storing the root credential or any plaintext token.

## Persistence Notes

- Raft: bucket `identities` keyed by `id`, plus a hash index for authentication; both are rebuilt from the snapshot on restore.
- bbolt single-node: the same buckets in `store.db`.
- Snapshot schema 1 restores with an empty registry; schema 2 is the only written format.
- The root credential is never written anywhere.

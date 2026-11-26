# Anchor Safe: Encrypted Local Secret Core Data Model

## Scope

- Related acceptance IDs: `AC-001`..`AC-013`
- Related decision IDs: `DEC-001`..`DEC-004`, `DEC-008`
- Status: `changed`
- This feature establishes the persisted format; later features must reuse or explicitly migrate it.

## Entities

### DM-001 Store Metadata

- Purpose: identify the store instance and the on-disk format version.
- Source of truth: bbolt bucket `meta`.
- Invariants: created once, never changes; present before the first project is written.
- Related acceptance IDs: `AC-007`, `AC-008`
- Related decision IDs: `DEC-002`
- Fields:
  - `store_id` - UUID string, required, immutable; generated at first start.
  - `schema_version` - integer as text, required; `1` in this slice.
- Lifecycle:
  - created on first successful start with an empty data directory.
  - never updated except by an explicit migration.
- Failure or consistency notes:
  - a missing `store_id` with a non-empty `projects` bucket is a corruption error, not a silent regeneration.

### DM-002 Project Record (persisted)

- Purpose: the only bytes that reach disk for a project.
- Source of truth: bbolt bucket `projects`, key = project name.
- Invariants: exactly one record per project; `revision` matches the encrypted document.
- Related acceptance IDs: `AC-002`, `AC-004`, `AC-007`
- Related decision IDs: `DEC-002`, `DEC-004`
- Fields:
  - `v` - integer, required; record format version, `1`.
  - `alg` - string, required; `TINK_AES256_GCM`.
  - `revision` - unsigned integer, required; monotonic, starts at 1.
  - `ciphertext` - base64 string, required; Tink AEAD output, non-empty.
- Lifecycle:
  - created by the first successful write to the project, revision 1.
  - updated by any field write or delete, revision incremented by exactly one.
  - removed only by an explicit project deletion, which is out of scope.
- Failure or consistency notes:
  - a record whose ciphertext fails decryption is a hard error; never partially returned.
  - `revision` is authenticated through the AAD, so tampering makes decryption fail.

### DM-003 Project Document (plaintext, never persisted)

- Purpose: the decrypted content of one project.
- Source of truth: exists only in memory between decryption and encryption.
- Invariants: `project` and `revision` equal the record key and record revision.
- Related acceptance IDs: `AC-001`, `AC-012`
- Related decision IDs: `DEC-003`
- Fields:
  - `schema` - integer, required; `1`.
  - `project` - string, required; must equal the bbolt key.
  - `revision` - unsigned integer, required; must equal `DM-002.revision`.
  - `fields` - object, required; may be empty; keys are field names.
- Lifecycle:
  - produced by decrypting `DM-002`; discarded after the response is written.
- Failure or consistency notes:
  - any mismatch between document and record is treated as corruption; the request fails closed.

### DM-004 Field Entry

- Purpose: one named secret value inside a project document.
- Source of truth: inside `DM-003.fields`.
- Invariants: value is non-empty UTF-8, at most 64 KiB.
- Related acceptance IDs: `AC-001`, `AC-004`, `AC-005`, `AC-011`, `AC-012`
- Related decision IDs: `DEC-003`
- Fields:
  - `value` - string, required, raw secret.
  - `updated_at` - RFC 3339 UTC string, required; informational only, not used for ordering.
- Lifecycle:
  - created by `PUT` on a missing field; replaced by `PUT`; removed by `DELETE`.
- Failure or consistency notes:
  - `updated_at` is not trusted for conflict resolution; `DM-002.revision` is.

### DM-005 Key Material

- Purpose: the Tink keyset used to encrypt and decrypt records.
- Source of truth: a file outside the data directory.
- Invariants: exactly one active keyset per store; file mode `0600`; never written to the store or to logs.
- Related acceptance IDs: `AC-003`, `AC-008`
- Related decision IDs: `DEC-008`
- Fields:
  - Tink binary keyset, opaque to this project; contains key IDs and the primary key.
- Lifecycle:
  - generated on first start when absent; loaded on every start.
  - rotation is out of scope for this slice; the keyset format already supports it.
- Failure or consistency notes:
  - a keyset that lacks the key ID found in a record causes `key_mismatch`, not silent plaintext.

## Relationships

- `DM-005 -> DM-001`: one keyset per store; the store is unreadable without it.
- `DM-001 -> DM-002`: one store has zero or more projects.
- `DM-002 -> DM-003`: one-to-one; the document is the decrypted form of the record.
- `DM-003 -> DM-004`: one project has zero or more fields.

## Derived Rules

- `AAD = "ans:v1|" + store_id + "|" + project + "|" + revision` (UTF-8, no trailing separator).
- Encryption: `document JSON -> Tink AEAD(primary key, AAD) -> base64 -> DM-002.ciphertext`.
- Decryption: parse record, decrypt with AAD built from record fields, parse document, then verify `project` and `revision` equality.
- Revision: `next = current + 1` for every successful write, including a delete that empties the project.
- Name validation: project `^[a-z0-9][a-z0-9.-]{0,62}$`; field `^[a-z0-9][a-z0-9._-]{0,127}$`.
- Size validation before encryption: value `<= 64 KiB`; serialized document `<= 1 MiB`.
- Resolve key format in responses: `"<project>#<field>"`, safe because `#` is excluded from both name grammars.

## State Transitions

- Project absent -> created: first successful field write; `revision = 1`.
- Project present -> updated: any successful field write or delete; `revision += 1`.
- Field absent -> present: `PUT`; field present -> replaced: `PUT`.
- Field present -> absent: `DELETE`; the project record remains with an empty `fields` object.
- Guards: invalid names and empty values never reach a transition; a decrypt failure never yields a transition.

## Out of Scope

- Value history, tombstones and previous revisions.
- Project deletion and renaming.
- Per-field encryption or field-level access control.
- Raft log entries, snapshots and replicated metadata (added in `raft-ha` with the same record bytes).
- Audit persistence; audit is stdout-only.
- Key rotation metadata and multiple active keysets.

## Persistence Layout

- Bucket `meta`: `store_id` -> UUID string; `schema_version` -> `"1"`.
- Bucket `projects`: `<project>` -> `DM-002` JSON.
- One bbolt transaction per write; no partial document is observable.
- The data file is opened by exactly one process (bbolt file lock), which satisfies `AC-013`.

# Anchor Safe: Per-Secret Encrypted Storage

## Scope Snapshot

- In scope: replace the single project document with an encrypted project index plus one encrypted record per secret, and serve project/secret reads from a batch store call.
- Out of scope: migration from schema 1/2, key rotation, plaintext metadata, per-field permissions, value history.

## Goal

Writes become proportional to one secret plus a small metadata index instead of the whole project, while project lists and details decrypt only the index and secret reveals/resolves read exactly the requested records. Secret and field names stay inside ciphertext. The public API, CLI, UI and placeholder grammar do not change.

## Primary User Flow

1. Starting point: a schema-3 store and an admin token.
2. Creating a project writes only an encrypted index; creating a secret adds an index entry and an empty encrypted secret record.
3. Writing a field rewrites that one secret record and the index metadata; other secrets are untouched.
4. Project list/detail reads indexes only; a secret reveal reads the index and one secret; resolve reads the index plus the requested secrets in one batch.
5. Failure path: a stale secret revision returns 409, a missing secret record fails closed, and schema-1/2 data returns `schema_unsupported`.

## User Stories

- P1 Story: as an operator, I write a field into a project with many large secrets without rewriting the others.
- P1 Story: as a viewer, I reveal one secret and the backend reads only that secret plus the index.
- P1 Story: as an Argo user, a manifest with refs across several secrets resolves in one leader-checked batch.
- P2 Story: as an admin, deleting a project removes its index and every secret record.

## MVP Slice

Deliver schema 3, the index/secret record split, the transactional store command, project/secret/field API behavior and batch reads (`AC-001`..`AC-011`). Compatibility, snapshots, audit, hard-break and performance proof follow (`AC-012`..`AC-017`).

## First Deployable Outcome

A fresh backend creates a project, two secrets with fields, lists the project from the index, reveals one secret, resolves references across both, and survives a restart with the same records. Inspecting a field write shows that only one secret record and the index changed.

## Scope

- Schema 3: encrypted project index and per-secret encrypted records.
- Opaque secret IDs in store keys; secret/field names inside the encrypted index.
- One transactional Raft/bbolt command per logical write (index + secret puts/deletes).
- Batch read from the store with one leadership check.
- Internal store/API migration; the public HTTP, CLI, UI and resolver contracts remain unchanged.
- Snapshot/restore, project deletion and audit coverage for both record kinds.
- Hard break: schema 1 and 2 stores are rejected; a fresh store is required.

## Context

- Today one encrypted document per project is rewritten and re-encrypted on every field or secret write; project listing decrypts every project to count visible secrets.
- The user chose per-secret ciphertext with an encrypted index and explicitly accepted a hard break because nothing is deployed yet.
- Project names remain plaintext bucket keys (as today); secret and field names must not leak into keys, logs or audit values.
- Store keys, AAD and Raft command shape are internal; the API, CLI, UI and `<ans:project/secret#field>` grammar are existing contracts and must stay stable.

## Dependencies

- `internal/model` for the index, secret document, revisions and AAD.
- `internal/crypto` for per-record encryption; `internal/store`, `bbolt` and `raft` for the new contract and transaction.
- `internal/api`, `internal/client`, `cmd/ans`, `ui/` and `internal/resolve` for unchanged external behavior.
- `authz` for role checks; no ACL change.

## Requirements

- RQ-001 A project index is one encrypted record keyed by project name; each secret is one separate encrypted record keyed by project and an opaque secret ID.
- RQ-002 The index contains the project revision, and for each secret its name, ID, revision, updated time and field names; it never contains a field value.
- RQ-003 AAD binds the record kind (`index` or `secret`), the store, the project, the secret ID for a secret record, and the record revision.
- RQ-004 Project create writes an index at revision 1; project delete removes the index and every secret record for that project.
- RQ-005 Secret create writes an index entry and an empty secret record; secret delete removes both; an empty secret is valid.
- RQ-006 A field put/delete updates one secret record and the index metadata in one atomic command; the project revision and the secret revision advance once.
- RQ-007 Project list/detail decrypt indexes only; they return names, revisions, field names and counts, never values.
- RQ-008 Secret reveal reads the index plus one secret record; field get reads the index plus one secret; both audit without values.
- RQ-009 Resolve reads the index plus the referenced secret records in one batch and remains all-or-nothing.
- RQ-010 The store offers a batch read for one project and a set of secret IDs with a single leadership check.
- RQ-011 The store applies an index update plus secret puts/deletes atomically with index-revision CAS; a rejected command leaves both record kinds unchanged.
- RQ-012 The public HTTP paths, JSON shapes, CLI commands, UI routes and `<ans:...>`/`<secret#field>` grammar stay unchanged.
- RQ-013 Schema 1 and schema 2 records are rejected with `schema_unsupported`; there is no compatibility reader or migration command.
- RQ-014 Audit events keep the current fields (`project`, `secret`, field names, decision, revision, ciphertext hash) and never contain values.
- RQ-015 Snapshots, restore and Raft failover preserve the index and every secret record.
- RQ-016 A field write must not rewrite, encrypt or transmit any other secret's ciphertext; a project list must not decrypt secret records.

## Non-Goals

- Migrating schema-2 data or keeping a schema-2 reader.
- Plaintext secret/field names in bbolt keys, Raft commands or snapshots.
- Key rotation or KMS integration.
- Per-field ACL, value history, rename, or project/secret export.
- Changing the placeholder grammar, API response shapes, CLI syntax, or UI routes.

## Acceptance Criteria

### AC-001 Schema-3 layout

- Why this matters: the storage shape is the feature.
- **Given** a fresh store and an admin token
- **When** the admin creates `payments`, a secret `database` and two fields
- **Then** bbolt holds one index record under `payments` and one secret record under an opaque ID, the index lists the secret name/ID/fields, and the secret record holds the values
- Evidence: decrypted store test and the two ciphertext records.

### AC-002 AAD isolation

- Why this matters: ciphertext must not be movable between secrets or projects.
- **Given** two secrets in one project and a valid record for one
- **When** the record is opened under the other secret ID or another project
- **Then** decryption fails and no value is returned
- Evidence: crypto tests with swapped records.

### AC-003 Project lifecycle

- Why this matters: the index is the project’s source of truth.
- **Given** an admin and a scoped editor
- **When** the admin creates, lists, reads and deletes a project
- **Then** create writes revision 1, list/detail come from the index, the editor gets 403, and delete removes the index and all secret records
- Evidence: API responses, index lookup and a scan for orphan secrets.

### AC-004 Secret lifecycle

- Why this matters: a secret is an independently written record.
- **Given** a project and an editor
- **When** the editor creates an empty secret, saves fields, reveals it and deletes it
- **Then** the index and secret revisions advance, reveal returns the fields, delete removes the record, and a duplicate name is 409
- Evidence: API responses and store records before/after.

### AC-005 Write isolation

- Why this matters: one field write must not touch other secrets.
- **Given** a project with two large secrets
- **When** one field is written in the first secret
- **Then** only the first secret record and the index ciphertext change; the second secret record is byte-identical
- Evidence: bbolt ciphertext digests before/after and the API write.

### AC-006 Batch read

- Why this matters: reveal and resolve must not make N leadership checks.
- **Given** one project with three secrets
- **When** a secret reveals and a resolve references two of them
- **Then** the store performs one leadership check and returns the index plus only the requested records
- Evidence: store call-count test and Raft read instrumentation.

### AC-007 Atomic index and secret update

- Why this matters: an index entry without a record (or the reverse) is corruption.
- **Given** a write that updates the index and one secret
- **When** the index CAS fails or the command is rejected
- **Then** neither the index nor the secret changes
- Evidence: FSM test with a stale index revision and unchanged ciphertexts.

### AC-008 Project deletion

- Why this matters: orphan ciphertext is a data-retention bug.
- **Given** a project with several secrets
- **When** the admin deletes it
- **Then** the index and every secret record are removed in one command and later reads return 404
- Evidence: bucket scan and API responses.

### AC-009 Resolve authorization and missing data

- Why this matters: the resolver contract is unchanged.
- **Given** refs to allowed and forbidden secrets, and a missing secret
- **When** resolve runs
- **Then** a forbidden ref yields 403 with no values, and a missing secret/field yields 404; an allowed batch returns every value
- Evidence: API tests and the forbidden/missing lists.

### AC-010 Filtered reads and ACL

- Why this matters: the storage change must not weaken authorization.
- **Given** project and secret-scoped identities
- **When** each lists and reads
- **Then** the project index is filtered by visible secrets and values remain unavailable outside a reveal
- Evidence: three-role API matrix and payload assertions.

### AC-011 External contracts unchanged

- Why this matters: clients and GitOps manifests must not change.
- **Given** the existing CLI, UI routes and resolver grammar
- **When** they run against the schema-3 backend
- **Then** commands, responses, paths and placeholders behave as before
- Evidence: client/CLI tests, UI browser checklist and filter goldens.

### AC-012 Snapshot and failover

- Why this matters: both record kinds must replicate.
- **Given** a three-node group with indexes and secrets
- **When** the leader fails or a node is restored from a snapshot
- **Then** the index and every secret record are present on the new leader and the restored node
- Evidence: Raft failover and restore tests.

### AC-013 Revision conflict

- Why this matters: concurrent saves must not lose fields.
- **Given** a secret loaded at revision N
- **When** another writer saves first and the first save uses N
- **Then** the first save returns 409 and neither the index nor the secret is partially updated
- Evidence: API conflict test and unchanged records.

### AC-014 Audit

- Why this matters: attribution stays the same.
- **Given** project/secret/field operations and resolve
- **When** they complete
- **Then** every event names the project, secret and field(s) with a decision and never a value
- Evidence: audit tests for allow and deny.

### AC-015 Hard break

- Why this matters: old and new records must not be mixed.
- **Given** a schema-1 or schema-2 store
- **When** the backend reads a project
- **Then** it returns `schema_unsupported` and does not partially read or write
- Evidence: schema fixture test and the runbook.

### AC-016 Performance shape

- Why this matters: this feature exists for write/read scaling.
- **Given** a project with one small secret and one large secret
- **When** a field in the small secret is written and the project is listed
- **Then** the write payload is bounded by the small secret plus the index, and the list decrypts one index per project, not secret records
- Evidence: recorded ciphertext sizes and decrypt/read counters in tests.

### AC-017 Corruption fails closed

- Why this matters: a broken record pair must not return a partial secret.
- **Given** an index entry whose secret record is missing or whose ID/revision does not match the index
- **When** the project is read or the secret revealed
- **Then** the request fails with a storage error and no values are returned
- Evidence: store/API corruption tests.

## Assumptions

- The index stores secret names, opaque IDs, revisions, updated times and field names; values live only in secret records.
- Secret IDs are random 16-byte hex values, generated once, never reused and never exposed in API responses.
- Project names remain plaintext bbolt keys, as today; secret/field names remain encrypted.
- The index revision is the project-level CAS; the secret revision is the conflict token for secret saves.
- A store transaction may update the index and several secret records in one Raft command, applied in one bbolt transaction.
- The external API, CLI, UI and grammar are unchanged; this is an internal storage rewrite.
- Nothing is deployed; schema 3 is a hard break with a fresh store and no migration, and one project index plus N secret records (no per-field records).

## Success Criteria

- SC-001 A field write in a project with a 1 MiB other secret does not rewrite that other secret (asserted by ciphertext digests).
- SC-002 A project list with 100 projects performs 100 index decrypts and zero secret decrypts.
- SC-003 A secret reveal completes in one store batch call and one leadership check.
- SC-004 Resolve of 20 refs across 5 secrets performs one leadership check and five secret reads.

## Edge Cases

- Empty project or secret: index at revision 1 with no secrets, or an index entry plus an empty record; reveal returns `{}`.
- Last field deleted: secret record remains with no fields; secret revision advances.
- Secret-only viewer: the index is filtered to that secret; reveal works, siblings 403.
- Stale secret revision: 409 with no index or secret mutation.
- Missing secret record: 500/storage error, never an empty value or partial map.
- Index entry with a missing or mismatched secret record: fail closed; transactional writes prevent app-created orphans.
- Schema 1/2: `schema_unsupported`; no partial read.

## Open Questions

- none

# Anchor Safe: Per-Secret Storage Data Model

## Scope

- Related acceptance IDs: `AC-001`..`AC-009`, `AC-012`, `AC-013`, `AC-017`
- Related decision IDs: `DEC-001`..`DEC-006`, `DEC-010`, `DEC-011`
- Status: `changed`

## Entities

### DM-001 Project index

- Purpose: encrypted catalog of one project's secrets and the project-level CAS/revision boundary.
- Source of truth: `projects` bucket, key = project name; plaintext exists only in backend memory.
- Invariants: `schema == 3`; `project` matches the key and AAD; `revision >= 1`; `secrets` non-nil; every secret name is valid and unique; every `id` is 32 hex chars and unique; every `revision >= 1` and `<= index.revision`; every field name is valid, sorted, unique; no field value here; serialized plaintext <= 1 MiB.
- Fields:
  - `schema` - int, always 3
  - `project` - string
  - `revision` - uint64, project/index revision
  - `secrets` - `map[string]SecretMeta`
- Lifecycle: created at revision 1 by project create; rewritten on secret create/delete and on every field write (metadata only); removed by project delete.
- Failure: a schema other than 3 is `ErrSchemaUnsupported`; a mismatched project/revision is corrupt; an index entry without a matching secret record makes reads fail closed.

### DM-002 Secret metadata

- Purpose: value-free description of one secret inside the index.
- Source of truth: `DM-001.secrets[name]`.
- Invariants: ID stable for the secret's lifetime; revision matches `DM-003.revision`; `fields` lists exactly the secret document's field names; `updated_at` set on create/write.
- Fields:
  - `id` - 32-char hex opaque ID
  - `revision` - uint64
  - `updated_at` - time
  - `fields` - sorted `[]string`, names only
- Lifecycle: created with the secret record; updated on every field write/delete; removed with the secret.
- Failure: a missing/mismatched secret record is corruption; an index-less record is never returned.

### DM-003 Secret document

- Purpose: the only place field values are stored.
- Source of truth: `secrets` bucket, key = `project + "/" + id`; plaintext only in backend memory.
- Invariants: `schema == 3`; `project` and `id` match the key/AAD; `revision >= 1`; `fields` non-nil; every field name valid/unique; values non-empty and <= 64 KiB; serialized plaintext <= 1 MiB.
- Fields:
  - `schema` - int, always 3
  - `project` - string
  - `id` - string
  - `revision` - uint64
  - `updated_at` - time
  - `fields` - `map[string]FieldEntry`
- Lifecycle: created empty with the secret; rewritten on field put/delete; removed by secret/project delete.
- Failure: empty value 400/413 at the API; size limit; corrupt record fails closed.

### DM-004 Store record

- Purpose: generic encrypted envelope for either an index or a secret document.
- Source of truth: `model.Record` (`v`, `alg`, `revision`, `ciphertext`).
- Invariants: revision equals the plaintext record revision; AAD binds kind, store, project, secret ID for secrets, revision.
- Lifecycle: written and deleted only by the transactional store command.

## Relationships

- `DM-001 -> DM-002`: one index owns many secret metadata entries.
- `DM-002 -> DM-003`: one metadata entry maps exactly one secret document by ID.
- Project key -> index; `project/id` -> secret document; no secret record is addressable without an index entry.

## Derived Rules

- Index revision increments on every accepted project write (project create, secret create/delete, field put/delete).
- Secret revision increments on every field put/delete; secret create starts at 1; delete removes it.
- CAS uses index revision for the transaction; secret save additionally checks the secret revision from the loaded metadata/doc.
- AAD:
  - index: `ans:v1|<store>|project|<project>|index|<revision>`
  - secret: `ans:v1|<store>|project|<project>|secret|<id>|<revision>`
- On reveal, the API requires `secret.project/id/revision` to match the index metadata and the field-name set to match; otherwise corrupt.

## State Transitions

- Project create -> index revision 1, empty secrets.
- Secret create -> index revision +1, secret metadata revision 1, empty secret document revision 1.
- Field put/delete -> index revision +1, secret revision +1, metadata fields/updated_at updated; one store transaction.
- Secret delete -> index revision +1, metadata removed, secret document deleted; one transaction.
- Project delete -> index and every `project/*` secret record deleted in one transaction.
- Schema 1/2 -> rejected before any transition.

## Out of Scope

- Schema migration, key rotation, per-field ACL, history, rename, plaintext metadata.
- Per-field records or per-secret sub-documents.

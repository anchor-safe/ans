# Anchor Safe: Project → Secret → Field Data Model

## Scope

- Related acceptance IDs: `AC-001`, `AC-004`..`AC-011`, `AC-018`
- Related decision IDs: `DEC-001`, `DEC-002`, `DEC-009`
- Status: `changed`

## Entities

### DM-001 Project document

- Purpose: encrypted container and revision boundary for every secret in one project.
- Source of truth: the `model.Record` written through `store.Store` (bbolt or Raft FSM); plaintext exists only in backend memory.
- Invariants: `schema == 2`; `project` matches the record key and AAD; `revision >= 1` and strictly increases; `secrets` and each `fields` map are non-nil; every name passes its regex; every value is non-empty and within `MaxValueBytes`; serialized plaintext stays under `MaxDocumentBytes`; no secret or field name contains `/` or `#`.
- Fields:
  - `schema` - int, always `2`
  - `project` - string, project name
  - `revision` - uint64, document revision; also part of the AAD
  - `secrets` - `map[string]Secret`, secret name → secret
- Lifecycle:
  - created by `POST /v1/projects` as revision 1 with an empty `secrets` map
  - updated by every secret/field write; document revision advances exactly once per accepted write
  - removed by `DELETE /v1/projects/{project}`; the stored record is deleted, not tombstoned
- Failure or consistency notes:
  - a schema-1 document is rejected with `ErrSchemaUnsupported`; it is never partially read
  - a decrypted document whose project or revision does not match the record is corrupt, never returned
  - a CAS failure is a conflict; a partially written document cannot exist because one record is replaced atomically

### DM-002 Secret

- Purpose: named group of fields and the authorization unit for teammates.
- Source of truth: `DM-001.secrets[name]`.
- Invariants: name matches the secret regex and is unique within the project; `revision >= 1`; `fields` is non-nil; every field key is unique and valid; `revision` advances on any change to the secret or one of its fields.
- Fields:
  - `revision` - uint64, secret revision
  - `updated_at` - time, last secret-level change
  - `fields` - `map[string]FieldEntry`
- Lifecycle:
  - created empty with revision 1 by `POST /v1/projects/{project}/secrets` or by the first field write / secret replace
  - updated by `PUT .../secrets/{secret}`, field PUT and field DELETE; document and secret revisions advance once per write
  - removed by `DELETE .../secrets/{secret}`; the document revision advances and the secret disappears
- Failure or consistency notes:
  - a stale `if_revision` on secret replace is a 409, never a silent overwrite
  - deleting the last field leaves the secret with an empty `fields` map, not a removed secret

### DM-003 Field

- Purpose: one resolvable key/value pair inside a secret.
- Source of truth: `DM-002.fields[name]`.
- Invariants: name matches the field regex; value is UTF-8 text, non-empty and at most `MaxValueBytes`; `updated_at` is set on every accepted write.
- Fields:
  - `value` - string
  - `updated_at` - time
- Lifecycle:
  - created or replaced by `PUT .../fields/{field}` or by `PUT .../secrets/{secret}`
  - removed by `DELETE .../fields/{field}` or by omission from a secret replace
- Failure or consistency notes:
  - empty value is a 400, oversize is a 413; neither mutates the document
  - a secret replace validates the whole field map before encrypting

### DM-004 Identity binding

- Purpose: grant a role on a project or on one secret.
- Source of truth: `authz.Identity.Bindings` in the replicated identity store; the map shape stays `map[string]Role`.
- Invariants: a key is either `<project>` or `<project>/<secret>` with valid names; the role is `viewer` or `editor`; effective role is `max(projectRole, secretRole)`; admin/root bypass; deny by default.
- Fields:
  - `bindings` - `map[string]Role`; the existing JSON/identity snapshot shape is unchanged
- Lifecycle:
  - created or replaced with the identity by `POST/PUT /v1/identities`
  - removed with the identity or by replacing the bindings map
  - a binding may reference a project or secret that does not exist yet (pre-provisioning)
- Failure or consistency notes:
  - a scope with extra `/`, an empty segment, an invalid name or an unknown role is a 400
  - a project binding plus a secret binding is valid; the higher role wins, so a secret viewer never downgrades a project editor

## Relationships

- `DM-001 -> DM-002`: one project owns zero or more secrets; a secret belongs to exactly one project.
- `DM-002 -> DM-003`: one secret owns zero or more fields; a field belongs to exactly one secret.
- `DM-004 -> DM-001/DM-002`: an identity binding points at a project or a `project/secret` pair; the referenced object may appear later.

## Derived Rules

- Effective role: `max(bindings[project], bindings[project + "/" + secret])`, with `viewer < editor`.
- Project visibility: admin/root, a project binding, or at least one binding with the `project/` prefix.
- Project summary: `secret_count` is the number of secrets visible to the caller, not the total.
- Resolve key: `project + "/" + secret + "#" + field`; the response map uses this key.
- Secret revision is display/audit metadata; CAS uses the document revision on disk and the secret revision in `if_revision`.

## State Transitions

- Project create -> record at revision 1, empty secrets.
- Secret create -> document revision +1, secret revision 1, empty fields.
- Field put/replace -> document revision +1, secret revision +1.
- Secret replace -> document revision +1, secret revision +1; one accepted write, all fields replaced.
- Field delete -> document revision +1, secret revision +1.
- Secret delete -> document revision +1, secret removed.
- Project delete -> record removed from the store; later reads return `ErrNotFound`.
- Schema 1 -> rejected before any transition; the store is not mutated.

## Out of Scope

- Per-field permissions; access stops at the secret.
- Secret or field history, versions, compare, rollback.
- Project/secret rename.
- Separate encryption per secret; the project remains the encryption/AAD boundary.
- Migration of schema-1 documents.

# Anchor Safe: Per-Secret Store Contract

## Scope

- Related acceptance IDs: `AC-001`..`AC-009`, `AC-012`, `AC-013`, `AC-017`
- Related decision IDs: `DEC-003`..`DEC-009`

## Key Layout

- `projects` bucket: project name -> index `model.Record`.
- `secrets` bucket: `project + "/" + secretID` -> secret `model.Record`.
- Project names cannot contain `/`; IDs are 32 hex characters, so the key is unambiguous.
- `meta` and identity buckets are unchanged.
- There is no record without a key; an index entry is the only way an ID is discoverable.

## Types

```go
type ProjectIndex struct {
    Name   string
    Record model.Record
}

type SecretRecord struct {
    ID     string
    Record model.Record
}

type ProjectReader interface {
    Index() (model.Record, error)
    Secret(id string) (model.Record, error)
    Secrets(ids []string) (map[string]model.Record, error)
}

type Store interface {
    StoreID(ctx context.Context) (string, error)
    ListProjects(ctx context.Context) ([]ProjectIndex, error)
    ReadProject(ctx context.Context, project string, fn func(ProjectReader) error) error
    PutProject(ctx context.Context, project string, index model.Record, ifIndexRevision uint64,
        puts []SecretRecord, deletes []string) error
    DeleteProject(ctx context.Context, project string) error
    Close() error
}
```

- `ListProjects` returns index ciphertexts; the API decrypts them for counts/visibility. One leadership check.
- `ReadProject` verifies leadership once, reads the index, then invokes `fn` with a reader for local index/secret reads. The reader is valid only inside `fn` and performs no further leadership checks.
- `Reader.Secret/Secrets` return `model.ErrCorrupt` when a requested record is absent; the API only requests IDs taken from the decrypted index.
- `PutProject` is one accepted write: index CAS and secret puts/deletes are one command and one bbolt transaction.

## Write Transaction

- Inputs: the new encrypted index, `ifIndexRevision` (0 means the index must not exist), secret records to put, secret IDs to delete.
- The FSM first checks the existing index revision:
  - `ifIndexRevision == 0`: no index may exist.
  - otherwise: an index must exist and its revision must match.
- In the same bbolt `Update`:
  - delete listed secret keys under `project/`,
  - put the index record,
  - put each secret record.
- If the CAS fails, no key changes; the result code is `revision_conflict`.
- The API loads the current index/secret in one `ReadProject`, applies the change, encrypts, and submits the transaction with the loaded index revision.
- Project delete removes the index and every `project/`-prefixed secret key in one bbolt transaction; a missing index is `not_found`.

## AAD

- Index: `ans:v1|<store>|project|<project>|index|<revision>`.
- Secret: `ans:v1|<store>|project|<project>|secret|<id>|<revision>`.
- A secret ciphertext opened under another project, ID or revision fails authentication.
- Index and secret records use the same `model.Record` envelope (`v`, `alg`, `revision`, `ciphertext`).

## Snapshots

- Snapshot schema 3 includes the `projects` and `secrets` buckets plus identity state.
- Restore replaces both buckets atomically.
- An index/secret mismatch after restore is a restore failure, not a partial read.
- `test/raft` restore and failover must cover at least one project with two secrets.

## Errors

| Error | Meaning |
|---|---|
| `ErrNotFound` | project/index or requested record is missing where the API expects a project |
| `ErrRevisionConflict` | index CAS failed |
| `ErrUnavailable` | no leader/quorum; writes and verified reads fail closed |
| `ErrNotInitialized` | store identity is absent |
| `model.ErrCorrupt` | index/secret pair is inconsistent, missing, or fails validation |
| `model.ErrSchemaUnsupported` | record schema is not 3 |

## Store Contract Tests

- Create a project index; create two secrets; list returns both index records.
- `ReadProject` reads the index and only the requested secrets; one VerifyLeader call in the Raft adapter.
- Field write updates the index and one secret; a second secret's ciphertext is byte-identical.
- Index CAS conflict leaves index and secrets unchanged.
- Secret delete removes the key; a subsequent read returns `ErrCorrupt` if the index is bypassed.
- Project delete removes the index and every secret key; a second delete is `ErrNotFound`.
- Snapshot/restore preserves both buckets; schema mismatch is rejected.

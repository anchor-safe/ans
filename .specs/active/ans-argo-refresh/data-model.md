# Reference Index Data Model

## Entities

```text
AppRef
  app_namespace   string  // Argo Application namespace, default argocd
  app_name        string  // ARGOCD_APP_NAME
  project         string  // ARGOCD_APP_PROJECT_NAME
  source_repo     string  // ARGOCD_APP_SOURCE_REPO_URL
  source_path     string  // ARGOCD_APP_SOURCE_PATH
  source_revision string  // ARGOCD_APP_SOURCE_TARGET_REVISION
  refs            []string // normalized project/secret#field
  updated_at      time.Time
```

`refs` are normalized resolver references (`project/secret#field`). Values
never enter the index.

## Keys

```text
app_refs:
  <app-namespace>/<app-name>/<source-repo>/<source-path> -> AppRef

field_refs:
  <project>/<secret>/<field>/<app-namespace>/<app-name>/<source-repo>/<source-path> -> {}
```

- `app_refs` keeps the last reported refs per application source.
- `field_refs` is the reverse lookup for a field change.
- Secret and project deletion use a prefix scan over `project/secret/` or
  `project/`; no secondary indexes are required initially.
- The source key prevents multi-source applications from overwriting each
  other. The application key is the namespace/name pair.

## ReferenceStore

An additive interface; `store.Store` stays unchanged:

```go
type ReferenceStore interface {
    UpsertAppRefs(ctx context.Context, app AppRef) error
    DeleteAppRefs(ctx context.Context, appKey AppKey) error
    AppsForField(ctx context.Context, project, secret, field string) ([]AppRef, error)
    AppsForSecret(ctx context.Context, project, secret string) ([]AppRef, error)
    AppsForProject(ctx context.Context, project string) ([]AppRef, error)
    ListAppRefs(ctx context.Context) ([]AppRef, error)
}
```

`UpsertAppRefs` is transactional: diff old/new refs, update `field_refs`, and
delete the source entry when `refs` is empty. No write occurs when the refs are
unchanged.

## Adapters

- `internal/store/bbolt`: buckets `app_refs` and `field_refs`; export/import in
  the existing store export document.
- `internal/store/raft`: deterministic `put_app_refs` and `delete_app_refs`
  commands, applied in one bbolt transaction; included in FSM snapshots and
  backup documents.
- `internal/store/storetest`: in-memory implementation used by API tests.

## Backup document

`backup.Document` gains an optional `refs` section:

```json
{
  "app_refs": [
    {
      "app_namespace": "argocd",
      "app_name": "blackbox-exporter",
      "project": "default",
      "source_repo": "...",
      "source_path": "helm/blackbox-exporter",
      "source_revision": "HEAD",
      "refs": ["payments/database#password"],
      "updated_at": "..."
    }
  ]
}
```

- Schema remains 3; old backups without `refs` restore with an empty index.
- Restore validates app/source keys and ref grammar; values are never present.
- The index is derivative: a missing section is recoverable when applications
  render again.

## Change mapping

| Change | Lookup |
|---|---|
| field set/delete with a different value | `AppsForField(project, secret, field)` |
| secret create/replace/delete | `AppsForSecret(project, secret)` |
| project delete | `AppsForProject(project)` |
| startup reconciliation | `ListAppRefs` |

## Invariants

- The index is replicated with the store, never contains plaintext.
- App/source keys are stable; refs are replaced atomically per source.
- Empty refs remove the source; Argo 404 removes all entries for the app.
- The index is written only when refs change, not on every render.

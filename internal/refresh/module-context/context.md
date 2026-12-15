# internal/refresh — Argo CD refresh targeting

## Purpose

Map committed Anchor Safe secret changes to Argo CD applications that registered
those fields, then request a bounded hard refresh. The package owns targeting,
debounce, retries, final refresh audit and startup reconciliation.

## Responsibilities

- Owns: `Change`/`Kind`, `ChangeSink`, `Refresher`, `Syncer`, `ArgoClient`,
  `Coordinator`, per-application debounce, refresh/sync retries, 404 index
  cleanup, final `argo_refresh`/`argo_sync` audit.
- Does not own: the reference index storage (`internal/store`), secret writes
  (`internal/api`), or Argo's sync policy semantics.

## How it works

- `api` enqueues value-free `Change` values after a successful write.
- For real changes the coordinator hard-refreshes first (`GET .../applications/{name}?refresh=hard`), which forces `NoCache=true` in Argo CD and refreshes its manifest cache (ans values live outside Git). It then, when sync is enabled (`argocd.refresh.sync`, default true), sends `POST .../applications/{name}/sync` with
  `{"name":"<app>","appNamespace":"...","prune":false,"dryRun":false}` and polls
  the Application until `operationState.phase` is terminal (bounded by
  `syncTimeout`, default 5m); finally it hard-refreshes again to update status.
- A sync `409` or `400 another operation is already in progress` waits for the
  running operation and retries sync once before the final refresh. Other
  non-5xx errors are not retried; 5xx responses follow the existing retry/backoff policy.
- Startup reconciliation and leader-failover passes use `KindReconcile` and
  refresh only; sync is skipped for reconciliation. Pre-sync refresh failure
  skips sync.
- Only the Raft leader schedules syncs/refreshes. The pending queue is in memory.
- A 2xx refresh response with a `ComparisonError` or `InvalidSpecError`
  condition is a refresh failure, not a success.
- The final result is one audit event per operation/application with no values.

## Key files

- `refresh.go` — types and constants.
- `coordinator.go` — queue, debounce, workers, retries, reconciliation.
- `argo.go` — Argo API client.
- `audit.go` — `argo_refresh` event.

## Public contracts

- `ChangeSink` is consumed by `internal/api`.
- `Refresher` and `StatusError` are implemented by `ArgoClient`; optional
  `Syncer` is implemented by `ArgoClient.Sync`.
- Orders: hard refresh (cache bust) first, then sync and wait for terminal
  `operationState.phase`, then a final hard refresh with
  `{"name","appNamespace","prune":false,"dryRun":false}` (never prune/force/replace); startup reconciliation is refresh-only.
- Sync timeout is configurable via `argocd.refresh.syncTimeout` / `ANS_ARGOCD_REFRESH_SYNC_TIMEOUT` (default 5m); `SyncError` reports Failed/Error phases.
- Audit operation names `argo_refresh` and `argo_sync`; application/app_namespace/decision fields.
- `StatusError` carries the operation (`refresh`/`sync`) and Argo's bounded error message for diagnostics.

## Gotchas

- Refresh/sync are fail-open for the secret write; never move them into the write path.
- Startup reconciliation and leader failover are refresh-only: never mass-sync.
- A 403 from missing `applications, sync` RBAC is audited as `argo_sync` error
  while refresh still runs; `409` and `400 another operation is already in
  progress` wait for the running operation and retry sync once.
- No secret value may enter Argo, audit or logs.
- One Argo instance is supported; app key is namespace/name plus source.
- A 404 removes the application from the index; a 10s debounce limits rotation
  storms.

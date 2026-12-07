# internal/refresh — Argo CD refresh targeting

## Purpose

Map committed Anchor Safe secret changes to Argo CD applications that registered
those fields, then request a bounded hard refresh. The package owns targeting,
debounce, retries, final refresh audit and startup reconciliation.

## Responsibilities

- Owns: `Change`/`Kind`, `ChangeSink`, `Refresher`, `ArgoClient`, `Coordinator`,
  per-application debounce, refresh retries, 404 index cleanup, final
  `argo_refresh` audit.
- Does not own: the reference index storage (`internal/store`), secret writes
  (`internal/api`), or Argo's own sync.

## How it works

- `api` enqueues value-free `Change` values after a successful write.
- `Coordinator` resolves targets through `store.ReferenceStore`, coalesces them
  per application, and sends `GET .../applications/{name}?refresh=hard`.
- Only the Raft leader schedules refreshes. Startup reconciliation lists indexed
  apps and refreshes them in a staggered pass; the pass repeats when a node
  becomes leader after failover. The pending queue is in memory.
- A 2xx Argo response with a `ComparisonError` or `InvalidSpecError` condition
  is a refresh failure, not a success.
- The final result is one audit event per application with no values.

## Key files

- `refresh.go` — types and constants.
- `coordinator.go` — queue, debounce, workers, retries, reconciliation.
- `argo.go` — Argo API client.
- `audit.go` — `argo_refresh` event.

## Public contracts

- `ChangeSink` is consumed by `internal/api`.
- `Refresher` and `StatusError` are implemented by `ArgoClient`.
- Audit operation name `argo_refresh`; application/app_namespace/decision fields.

## Gotchas

- Refresh is fail-open for the secret write; never move it into the write path.
- No secret value may enter Argo, audit or logs.
- One Argo instance is supported; app key is namespace/name plus source.
- A 404 removes the application from the index; a 10s debounce limits rotation
  storms.

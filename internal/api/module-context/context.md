# internal/api — HTTP contract

## Purpose

Expose the `/v1` API: bearer auth, project/environment/secret/field operations, resolve,
identity/cluster/backup admin routes, application reference registration and
refresh change hooks.

## Responsibilities

- Owns: request validation, status/error envelope, authorization checks,
  no-store/request-id middleware, leader forwarding, audit calls and write
  change notification.
- Does not own: storage, crypto, resolver grammar or Argo refresh execution.

## How it works

- `router.go` builds chi routes; all `/v1` routes authenticate and require a key. `/metrics` is unauthenticated Prometheus text.
- When `Options.BasePath` is set, the authenticated API is mounted at
  `<basePath>/v1`; `/healthz` and `/readyz` answer at the root (kubelet and
  cluster probes) and under the prefix (clients behind a prefix-only proxy);
  `/metrics` stays at the root.
- `applications.go` implements `POST /v1/applications/refs`; empty refs clear
  the application/source, and `ReferenceStore` is optional (503 when absent).
  Registration requires admin or the `can_register_apps` capability plus view
  access to every referenced project, environment or secret; otherwise it returns 403.
- Successful field/secret/project writes call `notifyChange`; same-value writes
  do not. Changes are value-free `refresh.Change` values.
- Data/identity writes use `store.AuditedStore`/`authz.AuditedStore` when
  available so the mutation and its audit event commit together; an audit
  failure rolls back and returns 503. Cluster/backup/escrow audit is best-effort.
- Writes take a per-project lock; reads are lock-free. The HTTP server and a
  request-timeout middleware bound request lifetime.
- `/readyz` requires a known leader when a `LeaderResolver` is configured.
- `cluster_health.go` owns the admin `GET /v1/cluster/node` and `GET /v1/cluster/health` views. The local view is `raft.Stats()` only; health is leader-forwarded, probes configured member URLs in parallel with a 1.5s timeout, disables redirects, bounds the body, and turns a failed member into a row error. `quorum` is `VerifyLeader`; `lag` is leader applied minus member applied. Probe URLs never come from a request.
- `resolve` authorizes every ref and returns values plus project revisions.

## Key files

- `router.go`, `handlers.go`, `secrets.go`, `projects.go`, `applications.go`, `changes.go`.
- `errors.go`, `validation.go`, `auth.go`, `authorize.go`, `forward.go`.

## Contracts

- Error envelope `{error:{code,message,details}}`; no-store and request id headers.
- API root is `/v1` or `<basePath>/v1`; health/readiness move with the prefix
  and stay available at the root; metrics never move.
- Registration: `POST /v1/applications/refs`, 204, `invalid_reference` on bad refs, 403 without `can_register_apps` or referenced-secret view access.
- `GET /v1/projects` returns visible environments with per-env secret counts, filtered like project detail (project-wide, env-wide or secret bindings).
- Create environment: `POST /v1/projects/{p}/envs` takes `{name, description?}`; delete is allowed only while empty. Create secret: `POST /v1/projects/{p}/envs/{e}/secrets` takes `{name, fields?}`. Fields are validated like `PUT`, stored in the same write as revision 1, and `secret_create` audits their names. `{name}` alone still creates an empty secret. Field names accept mixed case; project and secret names stay lowercase.
- Admin key routes expose keyset IDs and asynchronous re-encryption; value routes return 503 while maintenance is active. Backup status includes the active retention policy, pruned count and any retention error; audit remains value-free and refresh events use `argo_refresh`.
- `GET /v1/cluster/node` returns the local Raft stats and is never forwarded; `GET /v1/cluster/health` is leader-forwarded and returns per-member reachability, readiness, applied index, lag and error. Both are admin-only.

## Gotchas

- Never put values in logs, audit or refresh registrations; `secret_create` lists field names only.
- A rejected create (bad field name/value) must not bump the project revision or write an allow audit.
- Write notification is best-effort and must stay out of the failure path.
- `ARGOCD_APP_NAMESPACE` is not the Application namespace; the backend uses
  `argocd.refresh.appNamespace` for registrations that omit one, falling back to
  `argocd` when unset.
- Viewer/editor bindings do not imply registration; the identity needs the
  explicit `can_register_apps` capability (or admin/root).

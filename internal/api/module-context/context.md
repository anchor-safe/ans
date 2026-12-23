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

- `router.go` builds chi routes. `/v1/auth/methods` and `/v1/auth/login` are public; `/v1/auth/logout` and `/v1/auth/password` need a principal but not a key; all other `/v1` routes authenticate and require a key. Password login is registered only when enabled. `/metrics` is unauthenticated Prometheus text.
- `anchorage.go` exposes admin-only `GET /v1/anchorage/status` (state/version plus last backup upload/error) and `GET /v1/anchorage/backups` (object metadata); both proxy the configured Anchorage service and return `503 not_ready` when unavailable, with an empty `{enabled:false}` status when no Anchorage client is wired. No envelope contents or tokens leave the service.
- `auth_password.go` verifies Argon2id hashes, applies per-user lockout and per-process rate limits, and issues a session token. `users.go` is the admin surface: list/create users, link exactly one identity, reset/disable/revoke. A `must_change_password` principal may only call password change, logout and `/v1/me`.
- When `Options.BasePath` is set, the authenticated API is mounted at
  `<basePath>/v1`; `/healthz` and `/readyz` answer at the root (kubelet and
  cluster probes) and under the prefix (clients behind a prefix-only proxy);
  `/metrics` stays at the root.
- `applications.go` implements legacy `POST /v1/applications/refs` (kind `argocd`, backend-filled `registered_by`) and `GET .../secrets/{secret}/refs` returning generic usages filtered to that secret; `usages.go` implements `POST /v1/usages` for Argo/Ansible/GitLab/other consumers with `kind`, `name`, `namespace`, `project`, source location, `owner`, refs and backend-filled `registered_by`. Empty refs clear a source. `ReferenceStore` is optional (503 when absent); registration requires admin or `can_register_apps` plus view access to every referenced secret, otherwise 403; audit uses `usage_register` (legacy keeps `applications_register`).
- Project/environment/secret metadata (`display_name`, `description`, `owner`, `tags`, actors/timestamps) is additive optional JSON inside the encrypted index; existing keys are immutable slugs. Legacy create `{name}` still means slug; new creates accept `slug`/`display_name`; duplicate slugs return 409 `conflict` with `details.suggested_slug`. `PATCH /v1/projects/{p}`, `/envs/{e}`, `/secrets/{s}` update metadata with editor/admin permission and `project_metadata`/`env_metadata`/`secret_metadata` audit; field writes and copy preserve metadata. Views keep legacy slug fields and add `slug`, `display_name` and metadata.
- Successful field/secret/project writes call `notifyChange`; same-value writes
  do not. Changes are value-free `refresh.Change` values.
- Data/identity writes use `store.AuditedStore`/`authz.AuditedStore` when
  available so the mutation and its audit event commit together; an audit
  failure rolls back and returns 503. Cluster/backup/escrow audit is best-effort.
- Writes take a per-project lock; reads are lock-free. The HTTP server and a
  request-timeout middleware bound request lifetime.
- `/readyz` requires a known leader when a `LeaderResolver` is configured.
- `cluster_health.go` owns the admin `GET /v1/cluster/node` and `GET /v1/cluster/health` views. The local view is `raft.Stats()` only; health is leader-forwarded, probes configured member URLs in parallel with a 1.5s timeout, disables redirects, bounds the body, and turns a failed member into a row error. `quorum` is `VerifyLeader`; `lag` is leader applied minus member applied. Probe URLs never come from a request.
- `resolve` authorizes every ref and returns values plus project revisions. `check` (`POST /v1/check`) shares validation/authorization/read logic, discards values, returns `{"ok":true}` and audits op `check`.
- `secrets.go` `copySecret` atomically copies all fields within one project after source-view + target-edit checks; `overwrite` defaults false (409 `secret_exists`), audit `secret_copy` includes source scope and target refresh.
- `audit.Event` source fields (`source_project/source_env/source_secret`) are additive and used by copy.
- Bearer resolution order: root token, identity token hash, then session token hash. A session must match its user, identity and session epoch; disabled users and stale epochs fail closed. `/v1/me` reports `auth_method`, `user_id` and `must_change_password`.

## Key files

- `router.go`, `handlers.go`, `secrets.go`, `projects.go`, `applications.go`, `usages.go`, `check.go`, `changes.go`, `auth_password.go`, `users.go`.
- `errors.go`, `validation.go`, `auth.go`, `authorize.go`, `forward.go`.

## Contracts

- Error envelope `{error:{code,message,details}}`; no-store and request id headers.
- API root is `/v1` or `<basePath>/v1`; health/readiness move with the prefix
  and stay available at the root; metrics never move.
- Registration: `POST /v1/usages` and legacy `POST /v1/applications/refs`, 204, `invalid_reference`/`invalid_argument` on bad refs, 403 without `can_register_apps` or referenced-secret view access. `GET .../secrets/{secret}/refs` returns usages with only that secret's refs (403/404/503 rules). `POST /v1/check` returns 200 `{ok:true}` or resolve-shaped 400/403/404/503 without values. `POST .../secrets/{secret}/copy` accepts `target_env,target_secret,overwrite` and returns 201/200; same target 400, existing target 409 `secret_exists`.
- `GET /v1/projects` returns visible environments with per-env secret counts, filtered like project detail (project-wide, env-wide or secret bindings).
- Create environment: `POST /v1/projects/{p}/envs` takes `{name, description?}`; delete is allowed only while empty. Create secret: `POST /v1/projects/{p}/envs/{e}/secrets` takes `{name, fields?}`. Fields are validated like `PUT`, stored in the same write as revision 1, and `secret_create` audits their names. `{name}` alone still creates an empty secret. Field names accept mixed case; project and secret names stay lowercase.
- Admin key routes expose keyset IDs and asynchronous re-encryption; value routes return 503 while maintenance is active. Backup status includes the active retention policy, pruned count and any retention error; audit remains value-free and refresh events use `argo_refresh`.
- Anchorage admin routes are `GET /v1/anchorage/status` and `GET /v1/anchorage/backups`; both are admin-only and return `503 not_ready` when Anchorage/backup is unavailable, never keyset bytes or credentials.
- `GET /v1/cluster/node` returns the local Raft stats and is never forwarded; `GET /v1/cluster/health` is leader-forwarded and returns per-member reachability, readiness, applied index, lag and error. Both are admin-only.
- `POST /v1/auth/login` takes `{username,password}` and returns a token, expiry, user and identity. Unknown users and wrong passwords share one 401. `POST /v1/auth/password` requires the current password and revokes every session before returning a fresh token. Admin user routes are `/v1/users` and `/v1/users/{id}/{password,revoke}`.

## Gotchas

- Never put values in logs, audit or refresh registrations; `secret_create` lists field names only.
- A rejected create (bad field name/value) must not bump the project revision or write an allow audit.
- Write notification is best-effort and must stay out of the failure path.
- `ARGOCD_APP_NAMESPACE` is not the Application namespace; the backend uses
  `argocd.refresh.appNamespace` for registrations that omit one, falling back to
  `argocd` when unset.
- Viewer/editor bindings do not imply registration; the identity needs the
  explicit `can_register_apps` capability (or admin/root).

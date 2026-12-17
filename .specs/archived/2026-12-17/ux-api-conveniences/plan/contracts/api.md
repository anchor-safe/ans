# API Contract

## Scope

- Related acceptance IDs: `AC-005`, `AC-006`, `AC-007`
- Related decision IDs: `DEC-002`, `DEC-003`, `DEC-004`

All endpoints are under `/v1` (or `<basePath>/v1`), require authentication, use the existing `{error:{code,message,details}}` envelope, and never return or audit secret values.

## API-001 Secret usage references

- Purpose: show where and by whom a secret is used across Argo CD, Ansible, GitLab CI and other consumers.
- Trigger: `GET /v1/projects/{project}/envs/{env}/secrets/{secret}/refs`
- Inputs: path names validated with existing model rules.
- Outputs: `200 {"usages":[{"kind","namespace","name","project","source_repo","source_path","source_revision","owner","registered_by","updated_at","refs":["project/env/secret#field", ...]}]}`; `refs` contains only references to this secret and is sorted; `usages` is `[]` when none. Legacy Argo records without `kind` read as `kind:"argocd"`; `registered_by` may be empty for legacy records until re-registered.
- Errors: `400 invalid_argument`; `403 forbidden` without secret view access; `404 not_found` when the project/env/secret metadata does not exist; `503 not_ready` when the reference index is unavailable.
- Idempotency / Ordering: read-only; usages sorted by kind/namespace/name/repo/path.
- Notes: authorize before lookup; filter each usage's refs to the requested secret so sibling refs never leak. Read does not decrypt values and emits no audit event.
- Related acceptance IDs: `AC-005`

## API-002 Value-free reference check

- Purpose: validate references for CI/PR checks without returning values.
- Trigger: `POST /v1/check`
- Inputs: `{"refs":[{"project","env","secret","field"}, ...]}` with the same validation, deduplication and 256-reference limit as `/v1/resolve`.
- Outputs: `200 {"ok":true}` when every visible reference exists; no values or revisions.
- Errors: `400 invalid_argument` / `too_many_refs`; `403 forbidden` with `details.forbidden`; `404 not_found` with `details.missing`; `503` for backend/audit unavailability. Unauthorized refs are never checked for existence.
- Idempotency / Ordering: idempotent read; audit emits `check` with `fields` and allow/deny decision (allow audit is critical like resolve).
- Notes: shares the resolve read path but suppresses values; decrypted field names are checked locally and discarded.
- Related acceptance IDs: `AC-006`

## API-003 Same-project secret copy/promote

- Purpose: promote or clone all fields server-side without sending plaintext through the browser.
- Trigger: `POST /v1/projects/{project}/envs/{env}/secrets/{secret}/copy`
- Inputs: `{"target_env":"prod","target_secret":"database","overwrite":false}` — both target names validated with existing rules; `overwrite` defaults `false`.
- Outputs: `201 {project,env,secret,revision,project_revision}` when a new target is created; `200` with the same shape when an existing target is overwritten. Target `env`/`secret` identify the new secret; `revision` is the target secret revision.
- Errors: `400 invalid_argument` for invalid/same target; `403 forbidden` without source view or target edit permission; `404 not_found` for missing source/target env; `409 secret_exists` when target exists and `overwrite` is false; `503` for store/audit failures.
- Idempotency / Ordering: one project lock and one atomic `PutProjectWithAudit`; source is unchanged. New target revision is 1; overwrite preserves target ID, increments revision and replaces all fields with source values. A repeated `overwrite:false` returns 409.
- Notes: audit op `secret_copy` records target scope, field names and additive `source_project`/`source_env`/`source_secret`; emits target `refresh.Change` (`KindSecretChange`). Cross-project copy is out of scope.
- Related acceptance IDs: `AC-007`, `AC-008`

## API-004 Audit event source fields

- Additive optional JSON fields on audit events: `source_project`, `source_env`, `source_secret` (`omitempty`); existing events and clients remain compatible. Used by `secret_copy`; the audit detail view shows them when present.
- Related acceptance IDs: `AC-008`

## API-005 Generic usage registration

- Purpose: record usage location, owner and referenced fields for non-Kubernetes consumers (Ansible, GitLab CI, scripts) as well as Argo CD.
- Trigger: `POST /v1/usages`; CLI wrapper `ans usage register`.
- Inputs: `{"kind":"ansible","name":"db-prod","namespace":"prod","project":"infra","source_repo":"git@gitlab.example.com/infra/ansible.git","source_path":"playbooks/db.yml","source_revision":"main","owner":"dba-team","refs":["payments/prod/database#password"]}`. `kind` and `name` required; `namespace` required for `kind=argocd` and optional otherwise; `project`, source fields and owner optional; `refs` validated/deduplicated with `NormalizeRefs`, max 256 references, empty `refs` clears the record.
- Outputs: `204 No Content`; record is idempotently replaced by its `(kind, namespace, name, source_repo, source_path)` identity and appears in API-001.
- Errors: `400 invalid_reference` / `invalid_argument`; `403 forbidden` without the registration capability or without view access to every referenced secret; `503 not_ready` when the reference index is unavailable.
- Idempotency / Ordering: idempotent upsert; empty refs remove the record. Audit op `usage_register` records the consumer name/namespace, field refs and decision; never values.
- Notes: backend fills `registered_by` from the authenticated caller (not client input). Existing `POST /v1/applications/refs` keeps its request/response and maps to `kind=argocd`; old records without `kind` remain readable. Reuses capability `can_register_apps`.
- Related acceptance IDs: `AC-005`

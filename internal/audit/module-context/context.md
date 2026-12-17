# internal/audit — value-free audit events

## Purpose

Emit one JSON event per operation and persist the replicated, bounded audit log.

## Responsibilities

- Owns: `Event`, `Record`, filters/pagination, retention, token fingerprints,
  ciphertext digests and the `argo_refresh` application fields.
- Does not own: HTTP handlers or storage adapters.

## How it works

- Events carry time, request/caller, op, project/env/secret/field, optional source_project/source_env/source_secret, decision, revision/digest and duration; never a value. Source scope is additive (`omitempty`) and used by `secret_copy`; `usage_register` and `check` are additive ops.
- `argo_refresh` adds `application` and `app_namespace` for refresh results;
  `argo_sync` carries the same fields for sync results.
- The store appends/prunes events with the configured retention.

## Key files

- `audit.go`.

## Contracts

- Every value operation has an allow/deny event.
- Audit events never contain plaintext, tokens or Argo credentials.
- Time is RFC3339Nano UTC; IDs are strictly increasing in the store.

## Gotchas

- `Caller`/`CallerID` identify the actor; refresh uses the secret writer when
  available and a system trigger otherwise.
- Retention is count + age; do not bypass it for refresh noise.

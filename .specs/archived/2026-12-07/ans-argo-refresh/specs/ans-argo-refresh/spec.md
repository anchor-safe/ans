# Argo CD Refresh on Secret Change

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/module-context/context.md, internal/store/raft/module-context/context.md, cmd/module-context/context.md, test/module-context/context.md

## Scope Snapshot

- In scope: register which Argo CD application/source uses which Anchor Safe field, then hard-refresh only the affected applications after a secret change.
- Out of scope: multiple Argo instances, manual-sync forcing, persistent refresh outbox, UI, arbitrary render hooks.

## Goal

Secret updates leave Argo CD with manifests from the previous value, so operators hard-refresh consumers by hand. This feature registers application references at render time, maps field changes to affected applications, and requests a hard refresh automatically. Success means one field change refreshes only its consumers, the result is audited, and a failed refresh never blocks the secret write.

## Primary User Flow

1. `ans generate` renders an application and registers its application/source and field references.
2. An operator changes or deletes a secret field.
3. The backend maps the change to registered applications, debounces, and calls Argo `refresh=hard`.
4. Argo re-renders and auto-sync applies; the final refresh result is audited. If Argo is down, the write succeeds and the refresh retries.

## Scope

- Plugin reference collection, registration API, field-level index in bbolt/Raft and backup/snapshot.
- Change detection, per-application debounce queue, Argo hard-refresh client, retries, startup reconciliation, audit, chart/docs/e2e.

## Context

- One Argo CD instance; applications live in the configured Argo namespace (`argocd` by default).
- Argo API is reachable in-cluster; a scoped token with `applications, get, */*` is available.
- Applications use automated sync, so hard refresh is enough to apply changed manifests.
- The CMP plugin knows the application name, project and source from Argo environment variables.

## Dependencies

- Argo CD `GET /api/v1/applications/{name}?refresh=hard`.
- Existing bbolt/Raft store, backup document, audit log and CMP resolver.
- A Secret holding the Argo token and backend/chart configuration.

## Requirements

- RQ-001 `ans generate` registers application namespace/name, project, source repo/path/revision and field references on every render, including unresolved references and empty sets.
- RQ-002 The field-level index persists in bbolt/Raft, supports reverse lookup by field/secret/project, and keeps multi-source applications independent.
- RQ-003 A field create/update/delete refreshes only applications registered for that field; same-value writes are skipped.
- RQ-004 Secret create/replace/delete refreshes all consumers of the secret; project delete refreshes all consumers of the project.
- RQ-005 Affected applications are coalesced per application with a 10s debounce, bounded concurrency and retries; a 404 removes the application from the index.
- RQ-006 The backend calls Argo `refresh=hard`; no secret value is sent to Argo CD.
- RQ-007 The final result is audited as `argo_refresh` with application, project/secret/field, decision and caller; values never appear in audit or logs.
- RQ-008 Refresh failure never fails or rolls back the secret write; the queue retries and surfaces the error.
- RQ-009 The index is included in backup/snapshot documents; the Raft leader refreshes indexed applications in a staggered, rate-limited pass on startup and after a leader change, and followers never refresh.
- RQ-010 The feature is disabled by default, enabled by backend/chart configuration, and keeps existing API, schema, backup and audit value-free contracts intact.

## Non-Goals

- Multiple Argo CD instances or per-instance tokens.
- Forcing sync for manual-sync applications.
- Persistent refresh outbox across restarts.
- UI for refresh status.
- Refresh on same-value writes.
- Sending secret values to Argo CD, audit or logs.
- Changing the resolver grammar or annotation contract.

## Acceptance Criteria

### AC-001 Register application references

- **Given** an ans application renders with field references; **When** collection completes; **Then** the backend stores an application/source entry and field→application links; evidence: index lookup returns the application.

### AC-002 Field change refreshes only its consumers

- **Given** two applications use different fields of one secret; **When** one field changes; **Then** only its registered application is hard-refreshed; evidence: fake Argo receives one refresh; same-value writes send none.

### AC-003 Secret/project deletion and stale apps

- **Given** applications reference fields of a secret or project; **When** the secret/project is deleted or Argo returns 404; **Then** every affected application is refreshed and a missing app is removed; evidence: reverse-index and cleanup tests.

### AC-004 Hard refresh and audit

- **Given** an affected application; **When** the refresh finishes; **Then** Argo received `refresh=hard` and an `argo_refresh` audit event names the app/trigger without the value; evidence: fake-Argo capture and audit assertion.

### AC-005 Fail-open, retry and restart recovery

- **Given** Argo is unavailable, returns 5xx, or the backend restarts; **When** a secret changes; **Then** the write succeeds, retries run, and startup or new-leader reconciliation re-refreshes indexed applications; evidence: failure-path, startup and leadership tests.

### AC-006 Multi-source, unresolved refs and backup

- **Given** multiple ans sources, a missing field, or a restored backup; **When** references and field/backup change; **Then** sources do not overwrite each other, the waiting app refreshes when the field appears, and restored targeting works; evidence: multi-source, missing-field and backup round-trip tests.

### AC-007 Configuration and compatibility

- **Given** the feature is disabled or enabled with a token; **When** the backend starts and renders applications; **Then** disabled mode preserves existing behavior and enabled mode uses configured URL/token/namespace/debounce; evidence: config tests and existing regression suites.

## Assumptions

- One Argo namespace/instance; applications use automated sync.
- The plugin obtains app name, project, source repo/path from CMP environment variables.
- The Argo token can read all ans applications and cannot sync/admin.
- The index is small enough for the existing store/backup and survives restart.
- Startup hard refresh does not restart workloads unless the manifest actually differs.
- 10s debounce and bounded concurrency are acceptable and configurable.

## Edge Cases

- Empty references remove the application source from the index; Argo 404 removes all its entries.
- Pending in-memory work is lost on restart; startup reconciliation covers indexed apps.
- Empty index after upgrade or old backup: applications populate it on the next ans render.
- Invalid Argo token: refresh fails open and audits the error.
- Change during an in-flight refresh: mark dirty and refresh again.

## Open Questions

- none

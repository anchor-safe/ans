# Default Viewer Access

## Scope Snapshot

- In scope: an explicit per-identity `default_viewer` flag that grants viewer on every project and secret, with project/secret editor bindings as the only write overrides.
- Out of scope: per-project exclusions, a metadata-only role, global editor access, groups, per-field ACL, and making this the default for every identity.

## Goal

An administrator can create one read-only identity once and stop binding it to each project: the identity sees and reveals every current and future project, while edit access appears only where an editor binding is explicitly added. Success is visible when the same token lists a newly created project without an ACL change, can reveal its values, and still cannot change anything outside its editor scopes.

## Primary User Flow

1. Starting point: an administrator opens Access and creates an identity.
2. Main interaction: they enable **Viewer on all projects** and optionally add `editor` bindings for the projects or secrets this identity may change.
3. Outcome: the identity sees every project, reveals and copies values everywhere, and gets create/edit/delete controls only in its editor scopes.
4. Failure/fallback: turning the flag off or removing an editor binding removes that access on the next request; an identity without the flag keeps today's deny-by-default behavior.

## MVP Slice

- Flag resolution in authz, API and `/v1/me`, plus the Access checkbox and badge: AC-001 through AC-003.
- Revocation, compatibility and security evidence: AC-004 through AC-007.

## Scope

- `internal/authz`: identity field, role resolution, project/secret visibility.
- `internal/api`: identity create/update/list and `/v1/me` payloads.
- `ui/src`: session type, role helpers, Access form and badges.
- Tests and docs for the authorization model and its warning.

## Context

- Today roles come only from exact `project` and `project/secret` bindings; there is no wildcard and no default role. An identity with no binding sees nothing.
- `viewer` already means list, read and reveal; `editor` adds create, replace and delete. Roles are additive and the stronger wins.
- Identities are stored as JSON; adding a boolean field is backward compatible and does not change schema 3 or require a migration.
- Admin and root already act as editor everywhere; the new flag must not alter that.
- Reveals are audited individually; identity create/update/delete are audited too.

## Requirements

- RQ-001 An identity MUST have an explicit `default_viewer` boolean, off unless the administrator enables it.
- RQ-002 With `default_viewer` on, the identity MUST be viewer on every project and every secret, including projects created after the identity.
- RQ-003 A project `editor` binding MUST make the identity editor for that whole project; a `project/secret` `editor` binding MUST make it editor only for that secret. The stronger role wins over the viewer baseline.
- RQ-004 With `default_viewer` on and no editor binding, the identity MUST NOT create, edit or delete projects, secrets or fields, and MUST NOT manage identities.
- RQ-005 The identity API and `/v1/me` MUST expose `default_viewer`; create and update MUST accept it. Existing identities without the field MUST read as `false`.
- RQ-006 The Access UI MUST offer the flag on create/edit, show a clear badge for such identities, and keep editor bindings editable. The project workspace MUST show write controls only where an editor scope applies.
- RQ-007 The documentation and UI MUST state that this identity can reveal every secret in the workspace, that every reveal is audited, and that the flag does not grant write access.
- RQ-008 Admin and root behavior MUST stay unchanged, and an identity with `admin` true MUST remain editor everywhere regardless of `default_viewer`.

## Out of Scope

- Excluding one project or secret from a default viewer; access stays additive with editor overrides.
- A read-only role that hides values or forbids reveal; that would be a new role, not viewer.
- A global editor flag, workspace-wide defaults for all users, groups, or per-field ACL.
- Schema migration, new storage buckets, CLI changes, or remote API versions.
- Changing audit event names or adding value material to audit.

## Acceptance Criteria

### AC-001 Create and expose a default viewer

- **Given** an administrator on Access
- **When** they create an identity with **Viewer on all projects** enabled
- **Then** the identity is stored with `default_viewer: true`, `/v1/me` returns it, and Access shows a default-viewer badge.
- Evidence: API create response, `/v1/me` payload, Access screenshot.

### AC-002 Read every current and future project

- **Given** a default viewer and an existing workspace
- **When** the identity signs in, lists projects, and reveals a secret
- **Then** every project is listed, every secret is visible, values reveal and copy, and no create/edit/delete control is offered.
- Evidence: project list, reveal response and audit line, browser pass; repeat after creating a new project.

### AC-003 Editor only where bound

- **Given** a default viewer with `payments: editor` and `billing/invoices: editor`
- **When** the identity opens each project and secret
- **Then** it can edit all of `payments`, only `invoices` in `billing`, and remains read-only in every other project.
- Evidence: role-matrix test plus browser controls.

### AC-004 Revocation shrinks access

- **Given** an identity using the default viewer flag or an editor binding
- **When** an administrator disables the flag or removes the binding
- **Then** the next request no longer exposes those projects or write controls; existing tokens are not reissued.
- Evidence: API update followed by a fresh `/v1/me` and project request.

### AC-005 Backward compatibility

- **Given** an identity record written before this feature or an API client that ignores the new field
- **When** the identity is read or updated
- **Then** it behaves exactly as before with `default_viewer: false`, and the API stays additive with no schema migration.
- Evidence: store round-trip test, `/v1/me` for an old record, existing client tests.

### AC-006 Write denial without an editor scope

- **Given** a default viewer with no editor binding
- **When** it calls any create, update or delete endpoint and opens Access
- **Then** the backend returns `403`, the UI hides the controls, and no write or identity call is attempted.
- Evidence: endpoint role matrix, UI control counts, server logs.

### AC-007 Security messaging and audit

- **Given** a default viewer reveals a value
- **When** the reveal and identity changes are audited
- **Then** the audit contains the operation and identity but never the value, and the UI warns that this token can read the whole workspace.
- Evidence: audit assertions, dialog copy, storage/console inspection.

## Assumptions

- `viewer` keeps today's meaning, including reveal and copy; "read-only" is about writes, not about hiding values.
- The flag is per identity and opt-in; there is no workspace-wide default.
- Explicit viewer bindings remain valid but are redundant when the flag is on.
- Admin and root override all bindings; `default_viewer` is not a substitute for `admin`.
- No exclusions are needed in this version; an editor binding is the only override.

## Edge Cases

- A project created after the identity: it is visible without any ACL change.
- A secret-scoped editor binding under a default viewer: only that secret gets write controls.
- The flag turned off while the user is signed in: the next request loses read access; the UI updates on reload.
- Admin plus default viewer: admin behavior wins; the UI does not need both.
- Deleted project or secret: the normal 404/not-found behavior is unchanged.
- Empty workspace: the identity sees an empty project list, not an error.

## Open Questions

- none

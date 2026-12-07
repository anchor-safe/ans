# Anchor Safe: Embedded Web UI

## Scope Snapshot

- In scope: a single-page browser UI served by the backend that logs in with a scoped token, shows only the projects the caller may see, reveals and edits values, and lets admins manage identities.
- Out of scope: OIDC/SSO, per-field permissions, value history, approvals, mobile-specific layouts.

## Goal

Operators and teammates stop using curl. They open the backend URL, paste their own scoped token once per session, and work with the projects their token grants. The UI reflects `/v1/me`, but the backend remains the enforcement point: hiding a control is never the security boundary.

## Primary User Flow

1. Starting point: the backend is running and a person holds a scoped token with a role on one or more projects.
2. They open `/`, paste the token, and the UI validates it with `/v1/me`.
3. They see only their projects, open one, reveal fields, add or replace values, or delete a field after a confirmation.
4. An admin additionally opens an Access screen to create and revoke identities, copying each new token once.
5. Failure path: a wrong token returns to the login screen; a lost role shows a clear denial; a cluster election shows a retry banner.

## User Stories

- P1 Story: as an editor, I manage my project's secrets from a browser without seeing other projects.
- P1 Story: as a viewer, I can reveal values but the UI offers me no write actions, and the API rejects them anyway.
- P2 Story: as an admin, I issue and revoke tokens from the UI without touching the CLI.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-003`, `AC-004`, `AC-005`, `AC-006` first: serve the app, log in, list permitted projects, reveal a field, create or replace a value.

## First Deployable Outcome

The backend serves the built UI at `/`; the operator logs in with a token, opens a project, and changes a value against a running single-node backend.

## Scope

- Embedded single-page app served from the backend binary; same origin as the API; no external asset origins.
- Token login, session handling and logout.
- Project list, project view, per-field reveal, create, replace and delete.
- Role-aware controls driven by `/v1/me`.
- Admin Access screen for identity management.
- Loading, empty, error and not-ready states.
- Keyboard operation and labelled inputs.

## Context

- `authz` already provides scoped identities, per-project roles, `/v1/me`, and identity CRUD; the UI consumes them unchanged.
- The backend filters project listings by role; the UI does not implement authorization.
- The constitution requires the UI to be static assets embedded in `ans-backend`, with no external network dependency at runtime.
- A three-node cluster may return `503 not_ready` during elections; the UI treats it as retryable.
- Building the UI has tooling implications; the build pipeline is an implementation decision, not a user-visible contract.

## Dependencies

- Cross-spec: `authz` (`/v1/me`, identity endpoints, 401/403), `secret-core` (project and field endpoints), `raft-ha` (availability semantics).
- No runtime dependency on a CDN, font server or external API.

## Requirements

- RQ-001 The backend serves the UI at `/` with every asset coming from the backend origin; the page makes no request to another origin.
- RQ-002 Deep links under the app route, such as `/projects/payments`, return the app shell so client-side routing works on reload.
- RQ-003 The UI asks for a token, validates it with `/v1/me`, and shows an authentication error for an invalid or revoked token.
- RQ-004 The token is kept for the browser session only; logout clears it and all in-memory data; it never appears in the URL, a cookie or local storage.
- RQ-005 The project list shows exactly what the backend returns, including an explicit empty state, and can be refreshed.
- RQ-006 The project view lists field names with values masked; revealing one field shows its value and relies on the backend audit event.
- RQ-007 The operator can create a field and replace an existing value; validation errors from the API are shown next to the form.
- RQ-008 Deleting a field requires an explicit confirmation; cancelling changes nothing.
- RQ-009 Controls reflect the caller's effective role from `/v1/me`: a viewer sees no write controls, an editor sees them, and admins additionally see the Access screen.
- RQ-010 The Access screen lists identities without token material, creates an identity with a name, admin flag and project bindings, shows the new token once with a copy affordance and a warning, and revokes identities after confirmation.
- RQ-011 A non-admin cannot reach the Access screen; the UI hides it and the backend returns 403 for direct calls.
- RQ-012 API failures are shown with the error code and a matching action: 401 re-authenticate, 403 explain the missing role, 404 explain the missing resource, 413 explain the limit, 503 retry.
- RQ-013 Secret values never appear in local storage, session storage (other than the token), the URL, browser history or the console.
- RQ-014 The UI does not intercept or shadow `/v1`, `/healthz` or `/readyz`.
- RQ-015 Every screen has loading, empty and error states; a failed request never leaves a blank page.
- RQ-016 The primary flows are operable by keyboard, focus is visible, and every input has a label.

## Non-Goals

- OIDC, SSO, user accounts or group mapping.
- Per-field permissions, approvals or reveal requests.
- Value history, revisions UI or pinning.
- Generating random secrets, bulk import or export.
- Dark mode, internationalization, mobile-first layouts or offline support.
- Editing project names or deleting whole projects.
- Editing the root credential.

## Acceptance Criteria

### AC-001 The app is served and self-contained

- Why this matters: it must work in an air-gapped cluster.
- **Given** a running backend
- **When** the operator opens `/` and a deep link such as `/projects/payments`
- **Then** both return the app shell, every request goes to the backend origin, and the page loads no external asset
- Evidence: the browser network log and a reload of the deep link.

### AC-002 Login validation

- Why this matters: the UI must not show data before authentication.
- **Given** a fresh session
- **When** the operator enters a wrong token and then a valid one
- **Then** the wrong token shows an authentication error with no data, and the valid token opens the permitted project list
- Evidence: the two visible states and the `/v1/me` call.

### AC-003 Session lifecycle

- Why this matters: shared workstations must not keep credentials or data around.
- **Given** an authenticated session
- **When** the page is reloaded and then logout is pressed
- **Then** the reload keeps the session and remasks the values, and logout returns to the login screen with no stored data
- Evidence: the reloaded state, the login screen after logout, and a storage inspection.

### AC-004 Project list

- Why this matters: this is the entry point for every action.
- **Given** an editor bound to `payments` and a viewer bound to `billing`
- **When** each logs in
- **Then** each sees only their own project with its revision, and a backend with no projects shows an empty state
- Evidence: both lists and the empty state against a fresh backend.

### AC-005 Reveal

- Why this matters: the primary read path.
- **Given** an open project with a stored value
- **When** the operator reveals the field
- **Then** the value is displayed and the backend records a reveal event attributed to the identity
- Evidence: the rendered value and the audit line with the caller.

### AC-006 Create and replace a field

- Why this matters: the primary write path.
- **Given** an open project and an editor token
- **When** the operator adds `db-password` and later replaces it
- **Then** the field appears, the revision advances, and a re-read shows the new value; an invalid name or empty value shows the API error next to the form
- Evidence: the UI state and a CLI read matching the value.

### AC-007 Delete a field

- Why this matters: stale credentials must be removable.
- **Given** an open project with a field
- **When** the operator deletes it and confirms, and separately cancels the confirmation
- **Then** the confirmed deletion removes the field and advances the revision, and cancelling changes nothing
- Evidence: the two outcomes and the audit lines.

### AC-008 Role-aware controls

- Why this matters: the UI must not invite actions the API will deny.
- **Given** viewer, editor and admin tokens
- **When** each opens the same project
- **Then** the viewer has no write or delete controls, the editor has them, and only the admin sees the Access screen
- Evidence: screenshots for the three roles.

### AC-009 Admin Access screen

- Why this matters: admins need to issue and revoke tokens without the CLI.
- **Given** an admin session
- **When** the admin opens Access, creates an identity with a binding, and revokes another
- **Then** the list shows the new identity without token material, the creation response shows the token once with a copy affordance and a warning, and the revoked identity disappears
- Evidence: the list before and after, the one-time token panel, and a call with the revoked token failing.

### AC-010 Access is admin-only

- Why this matters: token management is the highest privilege.
- **Given** a viewer or editor session
- **When** the Access route is opened directly and the identity endpoints are called
- **Then** the UI does not offer the screen and the backend returns 403
- Evidence: the direct route and a direct API call.

### AC-011 Actionable error states

- Why this matters: operators must know whether to retry, re-authenticate or change input.
- **Given** API responses 401, 403, 404, 413 and 503
- **When** the corresponding interaction fails
- **Then** the UI names the code and offers the matching next action, and the page is not blank
- Evidence: each error state and its message.

### AC-012 No value persistence

- Why this matters: a shared browser must not retain secrets.
- **Given** a revealed value and a created field
- **When** application storage, the URL, history and the console are inspected
- **Then** the value appears in none of them; only the token is stored for the session
- Evidence: devtools inspection after the flows.

### AC-013 API and health routing untouched

- Why this matters: the CLI and the Argo plugin share the server.
- **Given** the UI is enabled
- **When** `/v1/projects`, `/healthz` and `/readyz` are requested
- **Then** they behave exactly as before and the UI does not intercept them
- Evidence: the existing suites plus a request to each path.

### AC-014 Keyboard operation

- Why this matters: basic accessibility is part of a usable operator tool.
- **Given** login, project list, project view and the field form
- **When** the operator navigates with Tab, Enter and Escape only
- **Then** every action is reachable, focus is visible, dialogs close on Escape, and inputs have labels
- Evidence: a keyboard-only pass and DOM assertions for labels.

### AC-015 Complete screen states

- Why this matters: a blank page is indistinguishable from a broken backend.
- **Given** slow, empty, failed and not-ready backend responses
- **When** each screen loads
- **Then** a loading state is shown first, empty data shows an empty state, and failures show an error with a retry action
- Evidence: the four states on the project list and project view.

## Assumptions

- Identities and tokens already exist; the UI does not create its own bootstrap credential.
- Token login is the authentication model for this iteration; OIDC is a later feature.
- The UI and API share an origin; TLS termination happens in front of the backend.
- A current evergreen desktop browser is used; no polyfills.
- Values are UTF-8 text; long or multi-line values render in a scrollable preformatted block.
- The build pipeline that produces the embedded assets is an implementation decision.

## Success Criteria

- SC-001 From page load to the project list takes under one second against a local backend.
- SC-002 A storage inspection after the primary flows finds no secret value.
- SC-003 The existing API, CLI and filter suites pass unchanged with the UI enabled.
- SC-004 The keyboard-only pass completes every primary flow.

## Edge Cases

- Empty backend: the project list shows an empty state with a hint that a field creates the project.
- Token revoked mid-session: the next request returns 401 and the UI returns to login, clearing data.
- Backend during a Raft election: a retry banner; the action can be repeated.
- Value with newlines, quotes or non-ASCII text: displayed verbatim.
- Field name or value rejected: the message appears next to the form, nothing is stored.
- Last field deleted: the project remains with an empty field list.
- Deep link to a project the caller cannot read: an explicit denial, not a blank page.
- Token with surrounding whitespace: trimmed before use.
- Two tabs sharing a session: logout in one clears the other on its next request.

## Open Questions

- none

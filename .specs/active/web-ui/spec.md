# Anchor Safe: Embedded Web UI

## Scope Snapshot

- In scope: a minimal browser UI served by the backend that lists projects, reveals fields, and creates, updates and deletes values using the existing API.
- Out of scope: user accounts, OIDC, per-project authorization, approvals, value history, secret generation.

## Goal

The operator stops juggling curl commands: they open the backend URL, paste the token once per session, and manage secrets in a browser. The UI is static, embedded in the backend binary, fetches everything through the existing `/v1` API, and never persists a secret value.

## Primary User Flow

1. Starting point: the backend is running and the operator knows its URL and bearer token.
2. The operator opens the root URL, pastes the token, and sees the project list.
3. They open a project, reveal a field, add or replace a value, or delete a field after a confirmation.
4. Outcome: the change is visible immediately, the revision advances, and the backend writes the usual audit event.
5. Failure path: a wrong token returns to the token screen; a not-ready cluster shows a retry banner; validation errors are shown next to the field.

## User Stories

- P1 Story: as the operator, I manage secrets from a browser without remembering API calls.
- P1 Story: as the security reviewer, I can confirm that values never land in browser storage or URLs.
- P2 Story: as the operator, I can tell whether the backend is temporarily unavailable versus misconfigured.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-003`, `AC-004`, `AC-005` first: serve the UI, gate on the token, list projects, reveal a field, create or update a field.

## First Deployable Outcome

`go run ./cmd/ans-backend` serves the UI at `/`; opening it in a browser, pasting the token, and adding a field works against a local store.

## Scope

- Static assets embedded in the backend binary; no build step and no external network.
- Token entry and session handling in the browser.
- Project list, project view, per-field reveal, create, update and delete.
- Error and not-ready states.
- Basic keyboard operation and accessible labels.

## Context

- The backend already exposes everything needed: `GET /v1/projects`, `GET /v1/projects/{name}`, `PUT/DELETE` field, and a shared bearer token.
- The constitution requires the UI to be minimal static assets embedded in `ans-backend`.
- The deployment is single-tenant with one shared token; there is no user identity to display.
- A Raft cluster may return `503 not_ready` during elections; the UI must treat it as retryable.

## Dependencies

- Cross-spec: `secret-core` — the `/v1` contract, error codes and audit events.
- `secret-core` and `raft-ha` for availability behavior during elections.
- No frontend framework, package registry or external asset host.

## Requirements

- RQ-001 The backend serves the UI from its root path with every asset embedded; the page makes no request to an external origin.
- RQ-002 The UI asks for the bearer token, validates it with an API call, and keeps it only for the browser session.
- RQ-003 The project list shows every project with its revision and supports an empty state.
- RQ-004 A project view lists field names and masks values until the operator reveals a field.
- RQ-005 Revealing a field displays its value and relies on the backend's existing audit event.
- RQ-006 The operator can create a field in a new or existing project and replace an existing value.
- RQ-007 The operator can delete a field after an explicit confirmation.
- RQ-008 API failures are shown with the error code and a next action: re-authenticate on 401, retry on 503, explain the limit on 413, and show not-found on 404.
- RQ-009 The UI never writes a secret value to local storage, the URL, history or the console; only the token may be stored for the session.
- RQ-010 The UI does not shadow `/v1`, `/healthz` or `/readyz`, and does not change any API behavior.
- RQ-011 Reloading the page keeps the session token but re-fetches values on demand; a revealed value does not survive a reload.
- RQ-012 The operator can operate the primary flows with a keyboard and every input has a label.
- RQ-013 The UI works on a current evergreen desktop browser without polyfills.

## Non-Goals

- User accounts, OIDC, roles or per-project authorization.
- Approval workflows or reveal requests.
- Value history, revisions UI or pinning.
- Generating random secrets.
- Bulk import or export.
- Dark mode, internationalization or mobile-specific layouts.
- A service worker or offline mode.
- Editing project names or deleting whole projects.

## Acceptance Criteria

### AC-001 UI is served and self-contained

- Why this matters: the UI must work in an air-gapped cluster.
- **Given** a running backend
- **When** the operator opens `/`
- **Then** the HTML, JavaScript and CSS load from the backend, and the page issues no request to another origin
- Evidence: browser network log with only same-origin requests.

### AC-002 Token gate

- Why this matters: the UI must not expose data without the token.
- **Given** a fresh browser session and a backend with data
- **When** the operator enters a wrong token and then the correct one
- **Then** the wrong token shows an authentication error and no project data, and the correct token opens the project list
- Evidence: two interactions and the visible states.

### AC-003 Project list

- Why this matters: this is the entry point to every action.
- **Given** projects `payments` at revision 3 and `billing` at revision 1
- **When** the project list loads
- **Then** both names and revisions are shown, sorted, and an empty backend shows an explicit empty state
- Evidence: the rendered list and the empty state with a different backend.

### AC-004 Reveal a field

- Why this matters: the primary read path.
- **Given** an open project with a stored value
- **When** the operator reveals the field
- **Then** the value is displayed and the backend records a reveal audit event
- Evidence: the rendered value and the audit log line for that field.

### AC-005 Create and update a field

- Why this matters: the primary write path.
- **Given** an open project
- **When** the operator adds `db-password` and later replaces it
- **Then** the field appears, the revision advances, and a re-read shows the new value
- Evidence: the UI state and a `GET` via the CLI or `curl` matching the value.

### AC-006 Delete a field

- Why this matters: stale credentials must be removable.
- **Given** an open project with a field
- **When** the operator deletes it and confirms
- **Then** the field disappears, the revision advances, and cancelling the confirmation changes nothing
- Evidence: the UI state and the audit log lines.

### AC-007 Error states are actionable

- Why this matters: an operator must know whether to retry, fix the token or change the input.
- **Given** a backend returning 401, 503, 404 or 413
- **When** the corresponding action is attempted
- **Then** the UI names the error code and offers the matching next action
- Evidence: screenshots of each state and the visible messages.

### AC-008 Values never persist in the browser

- Why this matters: a shared workstation must not leak secrets through browser storage.
- **Given** a revealed value and a created field
- **When** the application storage, URL, history and console are inspected
- **Then** the value appears in none of them; only the token is stored for the session
- Evidence: devtools inspection after the flows.

### AC-009 API routing is untouched

- Why this matters: the CLI and Argo plugin share the same server.
- **Given** the UI is enabled
- **When** `/v1/projects`, `/healthz` and `/readyz` are requested
- **Then** they behave exactly as before and the UI does not intercept them
- Evidence: the existing API test suite plus a request to each path.

### AC-010 Reload behavior

- Why this matters: refreshing must not leak or lose the session unexpectedly.
- **Given** an open project with a revealed value
- **When** the page is reloaded
- **Then** the token is retained for the session, the value is masked again, and re-revealing fetches it
- Evidence: the reloaded page state and a new reveal request.

### AC-011 Keyboard and labels

- Why this matters: basic accessibility is part of a usable operator tool.
- **Given** the project list, project view and field form
- **When** the operator navigates with Tab and Enter only
- **Then** every action is reachable, focus is visible, and inputs have labels
- Evidence: a keyboard-only pass and DOM assertions for labels.

## Assumptions

- The operator holds the shared bearer token; the UI has no user identity.
- The UI and API share an origin; TLS termination happens in front of the backend.
- Values are UTF-8 text; large values are displayed as preformatted text.
- The backend remains the only component that touches the key; the UI never sees ciphertext.
- A current evergreen desktop browser is used; no polyfills are required.

## Success Criteria

- SC-001 From page load to the project list takes under one second on a local backend.
- SC-002 A browser storage inspection after the primary flows finds no secret value.
- SC-003 The existing API test suite passes unchanged with the UI enabled.

## Edge Cases

- Empty backend: the project list shows an empty state and offers a "new field" form with a project name.
- Value with newlines, quotes or non-ASCII text: displayed verbatim in a preformatted block.
- Token rejected mid-session: the UI returns to the token screen and clears cached data.
- Backend not ready during a Raft election: a retry banner; the action can be repeated.
- Field name or value rejected by the API: the message is shown next to the field, nothing is stored.
- Last field deleted: the project remains with an empty field list.
- Token contains whitespace: it is trimmed before use.
- Very long value: the layout scrolls instead of breaking.

## Open Questions

- none

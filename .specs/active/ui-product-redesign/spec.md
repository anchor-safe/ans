# Product UI Redesign

## Scope Snapshot

- In scope: restyle and restructure the existing React UI into a product-grade shell with a project workspace (secret list + detail), a polished editor, and an Access screen.
- Out of scope: backend/API changes, an Audit screen, cross-project search, impersonation, dark mode, and new runtime dependencies.

## Goal

People who hold a scoped token get a clear, calm workspace instead of plain tables: a persistent shell shows where they are and what they can reach, the project page keeps the secret list and the selected secret side by side, and reveal, edit and save feel like one flow. Success is visible when the approved prototype's hierarchy and states work against the real API with authorization and masking unchanged.

## Scope

- `ui/src` layout, pages, components and styles; `docs/ui.md` and its screenshots.
- Existing routes only: `/projects`, `/projects/:project`, `/projects/:project/secrets/:secret`, `/access`, `/login`.
- Visual reference: the approved local prototype `bin/ui-prototype.html` (not shipped).

## Context

- React 19, React Router 7, Tailwind 4, Vite and Vitest; no component library and no new dependency.
- The API already returns project summaries, secret summaries with `updated_at`, whole-secret reveal, and `if_revision` saves.
- CSP is `default-src 'self'`: no external fonts, CDNs or inline styles; icons are inline components.
- The uncommitted show-values work in `SecretForm.tsx` and `docs/ui.md` is kept and restyled.
- The prototype's Audit screen and "Preview as" selector are design previews, not product behavior.

## Requirements

- RQ-001 The app shell MUST provide a branded sidebar (identity, permitted projects, Projects/Access nav), a top bar with breadcrumbs and the current scope, and a responsive collapse on narrow screens.
- RQ-002 The Projects screen MUST present permitted projects with revision and secret count, an admin-only create action, and loading, empty and error states.
- RQ-003 The project workspace MUST show the visible secret list beside the selected secret, offer an editor-only New secret action, update the URL on selection, and open the same selection from a deep link.
- RQ-004 The secret detail MUST mask values by default, reveal all fields with one action, allow copying a revealed field, hide them again, and keep Delete behind a confirmation.
- RQ-005 The editor MUST stay inside the detail panel, keep Fields/JSON, show values by default with Hide/Show, warn before removing fields, save atomically with `if_revision`, and mask values after save.
- RQ-006 Access MUST stay admin-only and MUST show identities with binding chips, create/edit with one-time token display, and revoke with confirmation.
- RQ-007 The visual system MUST use shared tokens and primitives (buttons, panels, badges, inputs) with consistent spacing, typography, focus rings and no external assets.
- RQ-008 Loading, empty, not-found, `409`, `401` and `503` states MUST explain what happened and offer the next action.
- RQ-009 Token storage, API calls, role checks, URL contents and rendering MUST NOT change; no secret value may enter storage, the URL, history, console or HTML.

## Non-Goals

- An Audit screen: the backend has no read endpoint; the prototype screen stays a preview.
- The "Preview as" identity switcher: production roles come from `/v1/me`.
- Cross-project or command-palette search; only the loaded project's secrets are filtered.
- Backend, API, authz, storage, schema, CLI and Helm changes; dark mode, custom fonts and new dependencies.

## Acceptance Criteria

### AC-001 Shell and navigation

- **Given** an authenticated user on any route
- **When** the page loads or they navigate
- **Then** the sidebar shows their identity and permitted projects, the top bar shows breadcrumbs, Projects is active, Access appears only for admins, and a reload keeps the route.
- Evidence: browser pass at 1440px and 375px; deep-link reload.

### AC-002 Project workspace

- **Given** an editor or viewer in a project
- **When** they select a secret or open `/projects/:project/secrets/:secret`
- **Then** the list and the matching detail render together, the URL reflects the selection, viewers see only bound secrets, and no value appears in the project payload.
- Evidence: browser pass; project API payload inspection.

### AC-003 Reveal, copy and hide

- **Given** a visible secret with masked fields
- **When** the user reveals, copies a field and hides
- **Then** one reveal reveals every field, copy returns the exact value, Hide masks them again, and the audit log records one `reveal_secret`.
- Evidence: browser pass; audit assertion in API tests.

### AC-004 Editor round trip

- **Given** an editor with a loaded secret
- **When** they edit rows or JSON and save
- **Then** values are visible by default, Hide/Show works, removals require confirmation, the save sends the loaded revision, a stale save shows `409` guidance, and the saved secret is masked with an incremented revision.
- Evidence: browser pass; Vitest for pure helpers; API tests for revision conflicts.

### AC-005 Access management

- **Given** an admin on Access
- **When** they create, edit or revoke an identity
- **Then** binding chips are readable, a new token is shown once, revoke asks for confirmation, and a non-admin is redirected.
- Evidence: browser pass; existing role-matrix test.

### AC-006 Visual system and responsiveness

- **Given** the shell, workspace and Access screens
- **When** viewed at 375px, 768px and 1440px
- **Then** shared tokens and primitives are used, controls keep visible focus and labels, dialogs keep Escape/focus behavior, and there is no horizontal overflow or clipped content.
- Evidence: screenshots and the manual checklist.

### AC-007 Security and build invariants

- **Given** the rebuilt embedded UI
- **When** the reveal, edit, sign-out and storage flows are exercised
- **Then** the token stays in `sessionStorage`, no value appears in storage/URL/console, CSP and security headers are unchanged, and `make ui-check` plus the UI/API Go tests pass.
- Evidence: `make ui-check`, `go test -race ./ui/ ./internal/api/`, browser storage inspection.

## Assumptions

- Every screen can be built from the existing `/v1` endpoints; no field is invented.
- Effective per-secret roles come from `roleFor` in `ui/src/permissions.ts`.
- Relative "updated" labels can be derived from `updated_at` and tested with a fixed clock.
- Root and admin identities keep editor behavior everywhere; the backend remains the boundary.

## Edge Cases

- Empty project, empty secret, missing or forbidden secret, and a project with one long name.
- Stale revision, `401` mid-session, `503 not_ready`, and a backend error on reveal or save.
- Long values and field names wrap or scroll without breaking the layout; narrow screens stack the detail under the list.

## Open Questions

- Confirm that the Audit screen is a separate feature; it needs a new read API and is not part of this UI pass.
- Confirm that no global search is expected in this pass; only the loaded project's secrets are filtered.

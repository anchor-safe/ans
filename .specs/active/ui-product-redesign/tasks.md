# Product UI Redesign Tasks

## Phase Contract

Inputs: `spec.md` for `ui-product-redesign` and the approved local prototype `bin/ui-prototype.html`.
Outputs: ordered UI-only tasks with acceptance coverage.
Stop if: a task needs a backend or API change.

## Surface Map

| Surface | Tasks |
|---------|-------|
| ui/src/index.css | T1.1, T4.3 |
| ui/src/components/ui.tsx, ui/src/components/icons.tsx | T1.2, T2.2, T3.2, T3.3, T4.2 |
| ui/src/format.ts, ui/src/format.test.ts | T1.3, T2.2, T3.2, T5.1 |
| ui/src/components/Layout.tsx | T2.1, T4.3 |
| ui/src/App.tsx | T3.1 |
| ui/src/pages/Projects.tsx | T2.2, T2.3 |
| ui/src/pages/Project.tsx | T3.1, T3.2, T3.4 |
| ui/src/components/SecretDetail.tsx | T3.1, T3.3, T3.4, T4.1 |
| ui/src/pages/Secret.tsx | T3.1 |
| ui/src/components/SecretForm.tsx, ui/src/components/JsonEditor.tsx | T4.1 |
| ui/src/pages/Access.tsx, ui/src/components/TokenPanel.tsx, ui/src/components/ConfirmDialog.tsx | T4.2 |
| ui/src/components/States.tsx | T3.4, T4.2 |
| docs/ui.md, docs/ui/ | T5.3, T5.4 |

## Implementation Context

- MVP Goal: the approved shell, project workspace, reveal/copy and editor work against the real `/v1` API with unchanged security behavior.
- Acceptance Boundaries: AC-001 through AC-007; AC-005 Access restyling may land after the workspace MVP.
- Key Rules: backend stays the authorization boundary; the token stays in `sessionStorage`; no secret value in URL, storage, history, console or HTML; CSP stays self-only with no external asset or font.
- Data/Domain Invariants: values are masked by default; one Reveal fetches the whole secret and is audited once; a save sends the loaded `if_revision`; project and secret roles are additive and the stronger wins.
- Contracts/Protocols: `/v1/me`, `/v1/projects`, `/v1/projects/{p}`, `/v1/projects/{p}/secrets/{s}`, `PUT` with `if_revision`, `/v1/identities`; client routes stay `/projects`, `/projects/:project`, `/projects/:project/secrets/:secret`, `/access`, `/login`.
- Proof Signals: `npm run build` typecheck, `make test-ui`, `make ui-check`, `go test -race ./ui/ ./internal/api/`, a recorded browser pass and fresh screenshots.
- Out of Scope: backend, Audit screen, cross-project search, impersonation, dark mode, new dependencies, custom fonts.
- DEC-001: the project route renders the list; the secret route renders the same workspace with the detail selected. Selecting navigates, so every selection is deep-linkable and reload-safe.
- DEC-002: filtering is client-side over the loaded project only; there is no cross-project search.
- DEC-003: the Audit screen is deferred because no read API exists; the prototype screen is reference only.
- DEC-004: no "Preview as" identity switcher; roles come from `/v1/me`.
- DEC-005: keep Tailwind 4, add design tokens in `index.css` and small local primitives; no component library.
- DEC-006: icons are inline SVG React components, satisfying the CSP.
- DEC-007: the uncommitted show-values work in `SecretForm.tsx` is kept and folded into the redesigned editor.
- DEC-008: create project, create secret and create identity open dialogs instead of permanent inline forms; editing an identity reuses the form in a dialog.

## Phase 1: Foundation

Goal: establish tokens, primitives and pure helpers so screens share one visual language.

- [x] T1.1 Add the design tokens and base styles — the app has one palette, radius, shadow, type scale and focus treatment. Touches: ui/src/index.css
      Proof: code ui/src/index.css
- [x] T1.2 Add shared primitives and an inline icon set — buttons, icon buttons, panels, badges, inputs, field labels and dialogs render from one place. Touches: ui/src/components/ui.tsx, ui/src/components/icons.tsx
      Proof: code ui/src/components/ui.tsx
- [x] T1.3 Add pure formatting helpers — plural counts and relative `updated_at` labels are deterministic and unit-tested with a fixed clock. Touches: ui/src/format.ts, ui/src/format.test.ts
      Proof: test ui/src/format.test.ts relativeTime

## Phase 2: Shell and Projects

Goal: deliver the product frame and a usable Projects screen.

- [x] T2.1 Rebuild the app shell — sidebar shows identity, permitted projects and Projects/Access nav; top bar shows breadcrumbs; both collapse cleanly on narrow screens. Touches: ui/src/components/Layout.tsx
      Proof: code ui/src/components/Layout.tsx
- [x] T2.2 Redesign the Projects screen — project cards or rows show revision and secret count with loading, empty and error states. Touches: ui/src/pages/Projects.tsx, ui/src/components/ui.tsx
      Proof: code ui/src/pages/Projects.tsx
- [x] T2.3 Move project creation into an accessible dialog — admins create a project from the header; focus, Escape and validation keep working. Touches: ui/src/pages/Projects.tsx, ui/src/components/ui.tsx
      Proof: code ui/src/pages/Projects.tsx create

## Phase 3: Project Workspace

Goal: make list, detail, reveal and copy one coherent project surface.

- [x] T3.1 Restructure project routing into a workspace — the project and secret routes render the list plus an optional detail without losing deep links. Touches: ui/src/App.tsx, ui/src/pages/Project.tsx, ui/src/components/SecretDetail.tsx, ui/src/pages/Secret.tsx
      Proof: code ui/src/App.tsx
- [x] T3.2 Build the secret list — each row shows name, field count, revision, relative update time and effective role, with a local filter and empty state. Touches: ui/src/pages/Project.tsx, ui/src/components/ui.tsx, ui/src/format.ts
      Proof: code ui/src/pages/Project.tsx
- [x] T3.3 Build the secret detail — metadata, masked rows, one Reveal, per-field copy after reveal, Hide, editor-only Edit/Delete and a delete confirmation. Touches: ui/src/components/SecretDetail.tsx, ui/src/components/ui.tsx
      Proof: code ui/src/components/SecretDetail.tsx
- [x] T3.4 Handle workspace edge states — missing/forbidden secret, loading, empty project and a stacked narrow layout are explicit and retryable. Touches: ui/src/pages/Project.tsx, ui/src/components/SecretDetail.tsx, ui/src/components/States.tsx
      Proof: code ui/src/components/States.tsx

## Phase 4: Editor, Access and Polish

Goal: finish the editor and Access at the same quality, then make every screen responsive.

- [x] T4.1 Integrate the editor into the detail panel — Fields/JSON, values visible with Hide/Show, add/remove warning, atomic save, `409` guidance and masking after save. Touches: ui/src/components/SecretForm.tsx, ui/src/components/SecretDetail.tsx, ui/src/components/JsonEditor.tsx
      Proof: code ui/src/components/SecretForm.tsx
- [x] T4.2 Redesign Access — identities and binding chips, admin badge, create/edit dialog, one-time token panel and revoke confirmation; direct admin deep links wait for `/v1/me` instead of bouncing. Touches: ui/src/pages/Access.tsx, ui/src/components/TokenPanel.tsx, ui/src/components/ConfirmDialog.tsx, ui/src/components/RequireAdmin.tsx, ui/src/permissions.ts, ui/src/components/ui.tsx, ui/src/components/States.tsx
      Proof: code ui/src/pages/Access.tsx
- [x] T4.3 Polish responsiveness and accessibility — 375/768/1440 layouts, no horizontal overflow, labels, focus rings and dialog behavior are consistent. Touches: ui/src/components/Layout.tsx, ui/src/pages/Project.tsx, ui/src/pages/Access.tsx, ui/src/index.css
      Proof: code ui/src/index.css

## Phase 5: Validation

Goal: prove the redesign against the real API and leave it reviewable.

- [x] T5.1 Extend the Vitest suite — formatting helpers and any extracted pure logic are covered. Touches: ui/src/format.test.ts, ui/src/json.test.ts
      Proof: test ui/src/format.test.ts initials
- [x] T5.2 Run the build and Go gates — typecheck, UI tests, embedded build and UI/API Go tests pass. Touches: ui/ (build), ui/handler_test.go
      Proof: chore Makefile ui-check
- [x] T5.3 Update the UI documentation — model, routes, accessibility notes and the manual checklist describe the redesigned screens. Touches: docs/ui.md
      Proof: docs docs/ui.md
- [x] T5.4 Record the browser pass — root, editor and viewer flows at three widths, security storage inspection and fresh screenshots. Touches: docs/ui.md, docs/ui/
      Proof: docs docs/ui/secret-revealed.png

## Acceptance Coverage

- AC-001 -> T2.1, T2.2, T4.3, T5.4
- AC-002 -> T3.1, T3.2, T3.4, T5.4
- AC-003 -> T3.3, T5.2, T5.4
- AC-004 -> T1.3, T4.1, T5.1, T5.2, T5.4
- AC-005 -> T4.2, T5.3, T5.4
- AC-006 -> T1.1, T1.2, T3.4, T4.3, T5.4
- AC-007 -> T5.2, T5.4

## Notes

- Keep the UI-only boundary: if a screen needs data the API does not return, record the gap instead of adding a field.
- Reuse the existing `useApi`, `describeError` and `ConfirmDialog` patterns instead of introducing new state machinery.
- Prefer one shared primitive over repeated Tailwind class strings; keep overrides local and readable.

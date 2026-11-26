# Anchor Safe: Embedded Web UI Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: any AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| ui/ (Vite scaffold) | T1.1, T4.4 |
| ui/embed.go, ui/handler.go | T1.2 |
| internal/api, cmd/ans-backend | T1.3 |
| Makefile, .gitignore, Dockerfile, docs | T1.4, T4.3 |
| ui/src/auth.ts, api.ts, hooks | T2.1, T2.2 |
| ui/src/pages, components | T2.3, T2.4, T2.5, T3.1, T3.2, T3.3, T3.4, T4.1, T4.2 |

## Implementation Context

- MVP Goal: serve the embedded app, log in with a token, list permitted projects, reveal a field.
- Stack (DEC-001..004): React + Vite + TypeScript + Tailwind; `ui/dist` is generated and ignored; `go:embed` in the `ui` package behind the `ui` build tag; one binary, no CDN.
- Routing (DEC-005): API routes first; a catch-all serves `index.html` for non-API GET paths; `/v1`, `/healthz`, `/readyz` untouched.
- Session (DEC-006): token in `sessionStorage` only, trimmed; logout clears it and in-memory data; a global 401 returns to login.
- Security (DEC-008): strict CSP `default-src 'self'` with no inline script/style; `nosniff`, `no-referrer`, `DENY`; no raw HTML injection.
- Roles (DEC-009): drive UI from `/v1/me`; viewer no write controls, editor writes, admin also sees `Access`; backend is the boundary.
- Errors (DEC-007): map 401/403/404/413/503 to a message plus action; every screen has loading/empty/error states.
- Testing (DEC-010): Go handler tests for embed/fallback/headers; Vitest for pure helpers; UI flows verified with the manual checklist in `docs/ui.md`.
- Data/Contracts: no persistence besides the session token; no API changes; client routes `/`, `/projects/:project`, `/access`.
- Proof Signals: `go test -race ./ui/... ./internal/api/...`, `make ui-check`, `npm run test`, manual checklist results.
- Out of Scope: OIDC, per-field permissions, history, approvals, dark mode, i18n, mobile-first, offline.

## Phase 1: Shell and Serving

Goal: the binary serves a real app shell with correct routing and headers.

- [x] T1.1 Scaffold the Vite React TypeScript app with Tailwind, a minimal `index.html` and a production build written to `ui/dist`; pin the lockfile. Touches: ui/package.json, ui/package-lock.json, ui/vite.config.ts, ui/tsconfig.json, ui/index.html, ui/src/main.tsx, ui/src/index.css
      Proof: chore ui/package.json
      Proof: code ui/vite.config.ts
- [x] T1.2 Implement the Go embed and handler: serve assets with cache headers, serve `index.html` for unknown non-API GET paths, and add CSP and security headers. Touches: ui/embed.go, ui/handler.go, ui/handler_test.go
      Proof: code ui/handler.go NewHandler
      Proof: test ui/handler_test.go TestDeepLinkReturnsAppShell
- [x] T1.3 Mount the UI handler in the backend after the API routes and add a route test proving `/v1`, `/healthz` and `/readyz` are untouched. Touches: internal/api/router.go, internal/api/router_ui_test.go, cmd/ans-backend/main.go
      Proof: code internal/api/router.go New
      Proof: test internal/api/router_ui_test.go TestUIRouting
- [x] T1.4 Add `make ui`, `ui-check` and `ui-dev` targets; ignore `ui/dist` and document the tagged embedded build. Touches: Makefile, .gitignore, REPOSITORY_MAP.md
      Proof: chore Makefile
      Proof: chore .gitignore

## Phase 2: Auth and Read Path

Goal: a person can log in and read their permitted projects.

- [x] T2.1 Implement the session module: read/write/clear the token in `sessionStorage`, trim it, and expose a logout that clears data. Touches: ui/src/auth.ts, ui/src/auth.test.ts, ui/src/test/setup.ts, ui/vite.config.ts
      Proof: code ui/src/auth.ts
      Proof: test ui/src/auth.test.ts
- [x] T2.2 Implement the typed API client and `useApi` hook with the error-code mapping and a global 401 hook. Touches: ui/src/api.ts, ui/src/api.test.ts, ui/src/hooks/useApi.ts
      Proof: code ui/src/api.ts describeError
      Proof: test ui/src/api.test.ts
- [x] T2.3 Implement the app shell with React Router, protected routes, the login screen and logout. Touches: ui/src/App.tsx, ui/src/pages/Login.tsx, ui/src/components/Layout.tsx
      Proof: code ui/src/App.tsx
      Proof: code ui/src/pages/Login.tsx
- [x] T2.4 Implement the project list with loading, empty, error and refresh states. Touches: ui/src/pages/Projects.tsx
      Proof: code ui/src/pages/Projects.tsx
      Proof: code ui/src/hooks/useApi.ts
- [x] T2.5 Implement the project detail view with masked fields and per-field reveal. Touches: ui/src/pages/Project.tsx, ui/src/components/SecretField.tsx
      Proof: code ui/src/pages/Project.tsx
      Proof: code ui/src/components/SecretField.tsx

## Phase 3: Write Path and Access

Goal: editors manage values and admins manage identities.

- [x] T3.1 Implement the field form for create and replace, surfacing API validation errors next to the input. Touches: ui/src/components/FieldForm.tsx, ui/src/pages/Project.tsx
      Proof: code ui/src/components/FieldForm.tsx
      Proof: code ui/src/pages/Project.tsx
- [x] T3.2 Implement the delete confirmation dialog with confirm, cancel and Escape handling. Touches: ui/src/components/ConfirmDialog.tsx, ui/src/pages/Project.tsx
      Proof: code ui/src/components/ConfirmDialog.tsx
      Proof: code ui/src/pages/Project.tsx confirmDelete
- [x] T3.3 Implement role-aware rendering from `/v1/me` and the route guard for `/access`. Touches: ui/src/permissions.ts, ui/src/permissions.test.ts, ui/src/components/RequireAdmin.tsx, ui/src/components/Layout.tsx, ui/src/App.tsx
      Proof: code ui/src/permissions.ts
      Proof: test ui/src/permissions.test.ts
      Proof: code ui/src/components/RequireAdmin.tsx
- [x] T3.4 Implement the Access screen: identity list, create form with bindings, one-time token panel with copy and warning, revoke with confirmation. Touches: ui/src/pages/Access.tsx, ui/src/components/TokenPanel.tsx
      Proof: code ui/src/pages/Access.tsx
      Proof: code ui/src/components/TokenPanel.tsx

## Phase 4: Polish, Packaging and Validation

Goal: leave the UI operable, documented and reproducible.

- [x] T4.1 Apply loading, empty and error states consistently across screens and add the retry banner for 503. Touches: ui/src/components/States.tsx, ui/src/pages/Projects.tsx, ui/src/pages/Project.tsx, ui/src/pages/Access.tsx
      Proof: code ui/src/components/States.tsx
      Proof: docs docs/ui.md
- [x] T4.2 Complete the keyboard and label pass: labels, visible focus, dialogs close on Escape, no keyboard traps. Touches: ui/src/components, ui/src/pages
      Proof: code ui/src/index.css focus-visible
      Proof: code ui/src/components/ConfirmDialog.tsx
      Proof: docs docs/ui.md
- [x] T4.3 Add the Node build stage to the backend Dockerfile, embed it with `-tags ui`, and document local development and the security model. Touches: deploy/backend/Dockerfile, .dockerignore, Makefile, docs/ui.md, README.md, ui/embed.go, ui/stub.go, ui/CONTEXT.md
      Proof: chore deploy/backend/Dockerfile
      Proof: chore .dockerignore
      Proof: docs docs/ui.md
- [x] T4.4 Build `ui/dist`, run the Go handler tests and the manual browser checklist, and record the evidence. Touches: docs/ui.md, docs/ui/
      Proof: docs docs/ui.md
      Proof: test ui/handler_test.go

## Acceptance Coverage

- AC-001 -> T1.2, T1.3, T4.4
- AC-002 -> T2.1, T2.3
- AC-003 -> T2.1, T2.3
- AC-004 -> T2.4, T3.3
- AC-005 -> T2.5
- AC-006 -> T3.1
- AC-007 -> T3.2
- AC-008 -> T3.3
- AC-009 -> T3.4
- AC-010 -> T3.3, T3.4
- AC-011 -> T2.2, T4.1
- AC-012 -> T2.1, T4.4
- AC-013 -> T1.3
- AC-014 -> T4.2
- AC-015 -> T4.1

## Notes

- The API is not modified; if a screen needs a new endpoint, stop and return to the spec.
- Never render a value with raw HTML; values go through React text nodes.
- `ui/dist` is generated and ignored; embedding requires `-tags ui` (`make build-embedded` or Docker).
- Manual checklist evidence belongs in `docs/ui.md`, not in `tasks.md`.

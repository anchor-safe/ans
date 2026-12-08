# ui

## Purpose

Browser interface for Anchor Safe. A person with a scoped token lists their projects, reveals and edits values, and admins manage identities without using `curl`. The app is built by Vite and embedded into `ans-backend` so the runtime stays a single binary with no external origins.

## Responsibilities

Owns the React SPA, the token session, role-aware rendering, client-side routing and the HTTP handler that serves the embedded build. Embedding is behind the `ui` build tag; without it `New` returns `ErrNotBuilt` and the backend serves the API only. Does not own authorization (the backend enforces `/v1`), the secret format, or any storage of values.

## How it works

- `ui/embed.go` (`//go:build ui`) embeds `ui/dist`; `ui/handler.go` serves hashed assets with immutable caching and returns `index.html` for unknown non-API `GET`/`HEAD` paths. Without the tag, `ui/stub.go` makes `New`/`NewWithBase` return `ErrNotBuilt`.
- `NewHandlerWithBase` strips the configured base path for asset/client routes and injects `<base href="<basePath>/">`; assets are built relative by Vite so they resolve under the same prefix.
- `cmd/ans-backend/main.go` calls `ui.NewWithBase(cfg.BasePath)` and passes the handler to `api.Options.UI`; `internal/api/router.go` registers it with `r.NotFound`, so `<base>/v1`, `/healthz` and `/readyz` are never shadowed.
- `src/App.tsx` sets up `BrowserRouter` with the injected base path, the `/login` route and a guarded layout with `/projects`, `/projects/:project`, `/projects/:project/secrets/:secret` and admin-only `/access`.
- `src/base.ts` reads the runtime `<base>`; `src/api.ts` prefixes requests with it, so `/ans` produces `/ans/v1/...`.
- `src/auth.ts` keeps the token in `sessionStorage` only; `src/api.ts` sends it as a bearer token, maps errors to a message plus action, and clears the session on `401` (except when validating a token at login).
- `src/pages/Projects.tsx` creates projects (admin) and lists permitted ones; `Project.tsx` lists permitted secrets; `Secret.tsx` masks values, performs one whole-secret reveal, and opens `SecretForm` for field-row or JSON editing. `useApi` and `States.tsx` standardize loading/error/reload.
- `src/permissions.ts` derives project and secret roles from `/v1/me`, including the optional `default_viewer` viewer baseline; editor bindings override it, controls are hidden for denied actions, and the backend remains the boundary.
- Tests: Vitest for session, API and role helpers; Go handler tests for embed, fallback, headers and route isolation; the manual checklist lives in `docs/ui.md`.

## Key files

- `ui/handler.go` — SPA handler, SPA fallback, CSP/security/cache headers.
- `ui/src/api.ts` — typed API client, `ApiError`, status→action mapping, identity DTOs.
- `ui/src/App.tsx` — routes, login gate, unauthorized bridge.
- `ui/src/pages/Project.tsx` — secret list and creation, role gating.
- `ui/src/pages/Secret.tsx` — masked fields, one whole-secret reveal, delete.
- `ui/src/components/SecretForm.tsx` — atomic save, Fields/JSON, removal warning; `ui/src/json.ts` holds the pure helpers.
- `ui/src/pages/Access.tsx` — identity list, creation with bindings, the default-viewer flag and warning, one-time token, revoke.
- `ui/vite.config.ts` — build to `dist`, `/v1` dev proxy, Vitest jsdom setup.

## Public contracts

- Go: `ui.New() (http.Handler, error)`, `ui.NewWithBase(basePath string)`, `ui.NewHandler(fs.FS)`, `ui.NewHandlerWithBase(fs.FS, basePath)` (requires `-tags ui` for `New`), and `ui.ErrNotBuilt`.
- Client routes live under `/` or `<basePath>/` (`/ans/`, `/ans/projects`, ...); the server returns the shell for unknown non-API paths.
- API usage: `/v1/me`, `/v1/projects`, `/v1/projects/{p}`, `POST /v1/projects`, `/v1/projects/{p}/secrets`, `/v1/projects/{p}/secrets/{s}`, `/v1/projects/{p}/secrets/{s}/fields/{f}`, `/v1/identities`.
- UI responses carry `Content-Security-Policy` (`default-src 'self'`, no inline), `X-Content-Type-Options`, `Referrer-Policy` and `X-Frame-Options`.

## Dependencies

React, React Router, Vite, TypeScript, Tailwind CSS, Vitest; the backend `/v1` contract (`authz`, `secret-core`).

## Consumed by

`cmd/ans-backend` (mounts the handler), `internal/api` (`Options.UI` and `router_ui_test.go`), `deploy/backend/Dockerfile` (Node build stage and `-tags ui`), `Makefile` (`ui`, `build-embedded`, `ui-check`, `ui-dev`, `test-ui`, `test-embedded`).

## Gotchas

- `ui/dist` is generated and **ignored by git**; `go:embed` needs it, so the `ui` build tag is mandatory for embedding. Run `make ui` after any `src` change, or use `make build-embedded`/Docker. `ui/node_modules` and `ui/dist` are excluded by `.dockerignore`.
- The SPA handler intentionally returns 404 for `/v1*`, `/healthz` and `/readyz`; do not add a catch-all before the API routes.
- CSP forbids inline scripts and styles and any external origin. No service worker, no CDN, no external fonts. `base-uri 'self'` allows the injected `<base>`.
- UI assets are relative; do not switch Vite back to absolute `/assets`, or subpath mounts will break at nested routes.
- Secret values are rendered only as React text nodes; never inject them as HTML or persist them (storage, URL, history, console). `SecretForm` works on a draft and the page clears values after a save.
- `GET /v1/projects/{p}` returns secret/field names only. `POST`/`PUT` use `project/secret`; a reveal calls `GET /v1/projects/{p}/secrets/{s}` and audits one `reveal_secret`. A save sends `if_revision`; a stale revision is a 409.
- Role checks come from `/v1/me`; unknown roles grant nothing, root/admin grant editor everywhere. A `default_viewer` identity reads every project but needs an editor binding to write. Hiding a control is UX, not security.

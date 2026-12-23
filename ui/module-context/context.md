# ui

## Purpose

Browser interface for Anchor Safe. A person with a scoped token lists their projects, reveals and edits values, and admins manage identities without using `curl`. The app is built by Vite and embedded into `ans-backend` so the runtime stays a single binary with no external origins.

## Responsibilities

Owns the React SPA, the token session, role-aware rendering, client-side routing and the HTTP handler that serves the embedded build. Embedding is behind the `ui` build tag; without it `New` returns `ErrNotBuilt` and the backend serves the API only. Does not own authorization (the backend enforces `/v1`), the secret format, or any storage of values.

## How it works

- `ui/embed.go` (`//go:build ui`) embeds `ui/dist`; `ui/handler.go` serves hashed assets with immutable caching and returns `index.html` for unknown non-API `GET`/`HEAD` paths. Without the tag, `ui/stub.go` makes `New`/`NewWithBase` return `ErrNotBuilt`.
- `NewHandlerWithBase` strips the configured base path for asset/client routes and injects `<base href="<basePath>/">`; assets are built relative by Vite so they resolve under the same prefix.
- `cmd/ans-backend/main.go` calls `ui.NewWithBase(cfg.BasePath)` and passes the handler to `api.Options.UI`; `internal/api/router.go` registers it with `r.NotFound`, so `<base>/v1`, `/healthz` and `/readyz` are never shadowed.
- `src/components/Layout.tsx` renders the sidebar project → environment tree from the project summaries; the active project auto-expands and env rows link to their workspace. It also hosts `QuickOpen` (`Ctrl/Cmd+K`) which fetches project metadata only, filters project/env/secret/field entries and copies field references without reveal calls.
- `src/App.tsx` sets up `BrowserRouter` with the injected base path, the `/login` route and a guarded layout with `/projects`, `/projects/:project` (environment overview), `/projects/:project/envs/:env` (environment workspace), `/projects/:project/envs/:env/secrets/:secret`, admin-only `/access`, `/audit`, `/backups` and `/operations` (Crow's Nest, including the node-health table).
- `src/base.ts` reads the runtime `<base>`; `src/api.ts` prefixes requests with it, so `/ans` produces `/ans/v1/...`.
- `src/theme.ts` owns the light/dark store: it reads `ans.theme` from `localStorage`, falls back to `prefers-color-scheme`, and `initTheme()` applies `data-theme` and `color-scheme` before React renders. `ThemeToggle` appears on login and in the sidebar.
- `src/index.css` defines every `--color-*` token; `:root[data-theme="dark"]` overrides them, so components consume tokens instead of hardcoded palette values.
- `src/components/Brand.tsx` holds `HarborMark` (mint mark for the sidebar) and `HarborBadge` (navy badge for login and the favicon); `ui/public/favicon.svg` mirrors the badge and is copied to `dist/`.
- `src/auth.ts` keeps the token in `sessionStorage` only; `src/api.ts` sends it as a bearer token, maps errors to a message plus action, and clears the session on `401` (except when validating a token at login).
- `src/pages/Login.tsx` offers Token and Login tabs when `/v1/auth/methods` reports password auth; password login stores the returned session token in `sessionStorage` and routes to `/password` while `must_change_password` is set. `src/pages/Password.tsx` changes the temporary password and replaces the token. `src/components/UsersPanel.tsx` is the Access → Users tab: create user (new or linked identity), one-time temporary password, reset, disable and revoke sessions. `src/components/TempPasswordDialog.tsx` is non-dismissible like TokenDialog.
- `src/pages/Projects.tsx` creates projects (admin) and lists permitted ones; `Project.tsx` is the environment overview (cards with description, counts and role; create/delete empty environments); `Environment.tsx` is the environment workspace (environment switcher, permitted secrets and secret creation). `src/components/SecretDetail.tsx` masks values, performs one whole-secret reveal, and offers masked per-field Copy (`GET .../fields/{field}`) plus Copy JSON (whole secret) through the clipboard without rendering values. `SecretForm` and the create dialog share `SecretFieldsEditor`. A field that parses as an object/array shows a compact JSON summary and opens `JsonFieldEditor`, which edits the value as a typed tree or raw JSON without switching the whole form. `useApi` and `States.tsx` standardize loading/error/reload.
- Project and secret lists have case-insensitive search and client-side pagination (`src/pagination.ts`, `src/components/Pager.tsx`); search resets the page and a shrinking result clamps to the last page.
- `src/pages/Audit.tsx` — admin value-free log page; reads initial filters from URL query params and shows source scope in event details.
- `src/slug.ts`, `src/hooks/useSlugDraft.ts`, `src/components/SlugFields.tsx` — free-form Name + immutable Slug create fields with automatic transliterated slug generation and conflict suggestions (`slug-2`, server 409 suggestions); `SecretMetadataDialog` edits value-free secret metadata.
- `src/secretFormats.ts` — pure `.env`/YAML/JSON serialization and `.env`/JSON import helpers; `SecretFieldsEditor` imports files into the draft and `SecretForm` guards dirty exits via `beforeunload` and capture-phase internal-link confirmation.
- `src/pages/Backups.tsx` shows data backup status/history, the admin-only Anchorage envelope backup panel (state/version, last upload/error and recent `ans-anchorage` object metadata from `/v1/anchorage/status` + `/v1/anchorage/backups` when configured), key escrow, and data-object history with independent loading/disabled/error states so a disabled or failed Anchorage panel does not hide the others.
- `src/progress.ts` counts in-flight `useApi` requests; `RouteProgress` shows a thin bar on navigation and `RoutePreloader` shows the Harbor mark only when a route is still pending after 350ms.
- `src/refresh.ts` is a small subscription bus. `useApi` subscribes to it, and mutations (project, secret, identity) call `invalidate()` so every mounted list, counter and detail panel refetches without a browser reload.
- `src/permissions.ts` derives project, environment and secret roles from `/v1/me`, including the optional `default_viewer` viewer baseline; editor bindings override it, controls are hidden for denied actions, and the backend remains the boundary.
- Tests: Vitest for session, API, role, refresh and pagination helpers; Go handler tests for embed, fallback, headers and route isolation; the manual checklist lives in `docs/ui.md`.

## Key files

- `ui/handler.go` — SPA handler, SPA fallback, CSP/security/cache headers.
- `ui/src/api.ts` — typed API client, `ApiError`, status→action mapping, identity DTOs.
- `ui/src/progress.ts` — pending-request store used by the route progress bar and slow overlay.
- `ui/src/components/RouteProgress.tsx` — thin navigation bar.
- `ui/src/components/RoutePreloader.tsx` — delayed Harbor overlay with the dial ring.
- `ui/src/theme.ts` — light/dark store, persistence, `initTheme`, `useTheme`.
- `ui/src/index.css` — Tailwind theme tokens, light defaults, dark overrides.
- `ui/src/components/Brand.tsx` — `HarborMark` and `HarborBadge` SVG marks.
- `ui/src/components/ThemeToggle.tsx` — login/sidebar theme switch.
- `ui/public/favicon.svg` — local badge favicon.
- `ui/src/App.tsx` — routes, login gate, unauthorized bridge.
- `ui/src/pages/Project.tsx` — project environment overview, environment create/delete and role gating.
- `ui/src/pages/Environment.tsx` — environment workspace, secret list/detail, environment switcher, search/pagination and role gating.
- `ui/src/components/SecretDetail.tsx` — masked fields, one whole-secret reveal, delete.
- `ui/src/components/SecretFieldsEditor.tsx` — shared Fields/JSON editor, validation, add/remove rows and a JSON tree preview.
- `ui/src/components/TokenDialog.tsx` — non-dismissible one-time token display with Copy and acknowledgement.
- `ui/src/components/RequireAdmin.tsx` — admin route gate that keeps a known admin page mounted while `/v1/me` refreshes.
- `ui/src/components/JsonFieldEditor.tsx` — per-field JSON dialog with an editable typed tree and a validated Raw tab.
- `ui/src/jsonTree.ts` — pure JSON type conversion, validation, summary and key helpers.
- `ui/src/components/JsonValueView.tsx` — read-only collapsible tree with a Raw toggle for object/array values.
- `ui/src/components/SecretForm.tsx` — atomic update, removal warning, uses the shared editor; `ui/src/json.ts` holds the pure helpers.
- `ui/src/refresh.ts` — invalidation bus consumed by `useApi`; call `invalidate()` after a successful mutation.
- `ui/src/pagination.ts` — pure page clamp/slice helper; `ui/src/components/Pager.tsx` renders the range and controls.
- `ui/src/pages/Access.tsx` — identity list, creation with bindings, the default-viewer flag and warning, one-time token, revoke.
- `ui/vite.config.ts` — build to `dist`, `/v1` dev proxy, Vitest jsdom setup.

## Public contracts

- Go: `ui.New() (http.Handler, error)`, `ui.NewWithBase(basePath string)`, `ui.NewHandler(fs.FS)`, `ui.NewHandlerWithBase(fs.FS, basePath)` (requires `-tags ui` for `New`), and `ui.ErrNotBuilt`.
- Client routes live under `/` or `<basePath>/` (`/ans/`, `/ans/projects`, ...); the server returns the shell for unknown non-API paths.
- Theme: `localStorage["ans.theme"]` is `light` or `dark`; `<html data-theme=...>` and `color-scheme` drive the CSS tokens. Without a saved value the store follows `prefers-color-scheme`.
- Brand: `HarborBadge` names itself “Anchor Safe”; `HarborMark` is decorative unless a `label` is passed. The favicon is `./favicon.svg`, so it resolves under the active base path.
- API usage: `/v1/me`, `/v1/projects` (project summaries with visible `envs`), `/v1/projects/{p}`, `POST /v1/projects`, `/v1/projects/{p}/envs`, `/v1/projects/{p}/envs/{e}/secrets`, `/v1/projects/{p}/envs/{e}/secrets/{s}`, `/v1/projects/{p}/envs/{e}/secrets/{s}/fields/{f}`, `/v1/cluster`, `/v1/cluster/health`, `/v1/keys/status`, `/v1/backups/status`, `/v1/anchorage/status`, `/v1/anchorage/backups`, `/v1/key-escrow/status`, `<basePath>/readyz`, `/v1/identities`, `/v1/auth/methods`, `/v1/auth/login`, `/v1/auth/logout`, `/v1/auth/password`, `/v1/users`.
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
- Use `--color-*` tokens for every themed surface, text and border. `bg-white`, `slate-*` and `red-*` are light-only and break the dark theme; the sidebar is intentionally dark in both themes.
- Primary buttons are the brand accent (teal light, mint dark); do not reintroduce the old ink button or a duplicate `accent` variant. Add new theme values under both `@theme` and `:root[data-theme="dark"]`.
- `initTheme()` must stay before `createRoot`; otherwise a saved dark choice flashes light on load.
- `SecretDetail` keeps revealed values until the hide animation ends, then masks; a re-reveal cancels the pending timer.
- The overlay must stay behind a delay threshold; showing it for every fast fetch makes navigation feel slower.
- The page-fade key is the project path, not the full secret path, so environment and secret selection neither remounts nor refetches the project.
- The boot splash lives in `index.html`; remove it in `main.tsx` after mount and keep it free of inline scripts/styles under the CSP.
- Lists come from `/v1/projects` and `/v1/projects/{p}` in full; search and pagination are client-side. Server-side paging would need an API contract change, not a UI-only one.
- JSON fields are still strings on the wire: the JSON tab serializes nested values, `structuredJson` only treats object/array text as a tree, and `JsonFieldEditor` stores compact JSON from Tree while Raw preserves the text as typed.
- Tokens are hash-only: never add a retrieval path. `TokenDialog` is non-dismissible so a stray backdrop click cannot lose the only copy of a new token.
- `RequireAdmin` must not unmount a page once `me` is known while `/v1/me` reloads; otherwise `invalidate()` drops in-flight dialog state such as the one-time token.
- Creating a secret must be one POST with its fields; the shared editor owns validation and the create button stays disabled while the field set is invalid.
- After a successful mutation call `invalidate()`; otherwise the sidebar counts and the other mounted pages keep their old data until a manual Refresh or reload.
- Secret values are rendered only as React text nodes; never inject them as HTML or persist them (storage, URL, history, console). `SecretForm` works on a draft and the page clears values after a save. Masked copy paths hold the fetched value only in a local promise result and write it straight to the clipboard; they must never assign it to revealed state or render it. Quick open uses metadata endpoints only. `Copy to…` is same-project and backend enforces source view + target edit; 409 `secret_exists` asks the user to enable overwrite.
- Create secret: `POST /v1/projects/{p}/envs/{e}/secrets` sends `{name, fields}`; the UI must not follow with a `PUT`, or the secret starts at revision 2. `fields` is omitted when empty. Field names accept mixed case; secret/project names stay lowercase.
- `GET /v1/projects/{p}` returns environments with secret/field names only. `POST`/`PUT` use `project/env/secret`; a reveal calls `GET /v1/projects/{p}/envs/{e}/secrets/{s}` and audits one `reveal_secret`. Masked Copy JSON also uses that endpoint (audited `reveal_secret`); masked per-field Copy uses `GET .../fields/{f}` (audited `reveal` with field context) and never fetches the whole secret. A save sends `if_revision`; a stale revision is a 409.
- Role checks come from `/v1/me`; unknown roles grant nothing, root/admin grant editor everywhere. A `default_viewer` identity reads every project but needs a project or environment editor binding to write. Hiding a control is UX, not security.

# Web UI

The backend serves a single-page React application from the same origin as the API. It is intended for people who hold a scoped token and prefer a browser over `curl`; the API, CLI and Argo CD plugin keep working unchanged.

## Build and run

| Command | What it does |
|---|---|
| `make ui` | `npm ci` and a production build into `ui/dist` |
| `make ui-check` | Rebuilds `ui/dist` and runs the Vitest suite |
| `make ui-dev` | Vite dev server on `:5173`, proxying `/v1` to `127.0.0.1:8080` |
| `make test-ui` | Vitest for the session, API and role helpers |
| `make build-embedded` | Builds `ui/dist` and compiles the backend with `-tags ui` |
| `go build ./...` | Compiles without Node; the binary serves the API only |

`ui/dist` is generated and ignored by git. Embedding lives behind the `ui` build tag: `make build-embedded` (and the Docker image) build the assets first and compile with `-tags ui`. A plain `go build ./...` compiles, tests and runs without Node, but that binary serves only the API and logs that the web interface is unavailable.

The backend image builds the UI in a Node stage and embeds it into the Go binary. At runtime the container is still a single static binary with no Node and no network access to a CDN.

For local development the Vite server is enough; it proxies `/v1` to a normal `go run` backend. Use `make build-embedded` when you need to check the embedded build itself.

## Local development

```bash
# terminal 1: backend
go run ./cmd/ans-backend --data-dir /tmp/ans-ui --key-file /tmp/ans-ui/keys/master.key --token dev-token-0123456789

# terminal 2: UI with hot reload
make ui-dev
# open http://127.0.0.1:5173/
```

The dev server proxies `/v1` to the backend, so the UI talks to the real API and the audit log records real identities.

## Security model

- The token lives in `sessionStorage` only. It is trimmed, never placed in the URL, a cookie or local storage, and logout clears it plus the in-memory data. A `401` from any request clears it and returns to the login screen.
- Responses from the UI handler carry `Content-Security-Policy: default-src 'self'` (no inline script or style), `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` and `X-Frame-Options: DENY`.
- Secret values are rendered as React text nodes inside a `<pre>` block; the UI never builds HTML from a value and never writes one to storage, history or the console.
- Authorization stays in the backend. The UI reads `/v1/me` to hide controls it knows will be denied, but every request is enforced server-side; hiding a button is not a security boundary.
- The SPA handler answers only non-API `GET`/`HEAD` paths. `/v1`, `/healthz` and `/readyz` are registered before the catch-all and never return the app shell.
- There is no service worker, no offline cache and no external font or asset origin.

Opening a project fetches the project document, which the API audits as `reveal_project`; the UI masks the values and re-fetches a single field through `GET /v1/projects/{project}/fields/{field}` when it is revealed, which records a `reveal` event attributed to the caller.

## Accessibility

- Every input has a label, either visible or `sr-only`; icon-only controls are avoided.
- `:focus-visible` draws a two-pixel outline on every interactive element.
- Dialogs are `role="dialog"` with `aria-modal`, labelled by their title and described by their body; `Escape` cancels, focus starts on Cancel, and returns to the invoking control on close.
- Tables use header cells; loading states use `role="status"`; errors use `role="alert"`.

## Manual browser checklist

Run against a local backend with a root token and at least one editor and one viewer identity. Record the date and result; a failed row blocks the release.

Last run: **2026-11-26**, Chromium headless driven by Playwright against a local backend, 33 assertions, all passed. 401/403/404/503 responses were produced with request interception; 413 was produced by intercepting the field write. Screenshots are stored in `docs/ui/`.

| # | Step | Expected | Result |
|---|---|---|---|
| 1 | Open `/` and `/projects/payments` | App shell both times; all requests same-origin | pass — deep link returned the shell; no external request |
| 2 | Sign in with a wrong token, then a valid one | Error with no data, then the project list | pass — error with no data, then the project list |
| 3 | Reload the page | Session kept, values masked again | pass — session kept, values masked again |
| 4 | Sign out | Login screen; `sessionStorage` empty | pass — login screen, `sessionStorage` empty |
| 5 | Editor sees `payments`; viewer sees `billing`; fresh backend | Only the bound project; empty state otherwise | pass — alice/carol saw `payments`, bob saw `billing`; empty state verified with an empty response |
| 6 | Reveal a field | Value shown; audit line has the identity | pass — value revealed; audit `reveal` with `caller=alice` at revisions 9, 12, 14 |
| 7 | Add `db-password`, replace it | Revision advances; re-read shows the new value | pass — revision 7→8 and 8→9; re-read returned the new value |
| 8 | Submit an invalid name and an empty value | API error next to the form; nothing stored | pass — `invalid field name` and `value must not be empty` next to the form |
| 9 | Delete a field, cancel, then confirm | Cancel changes nothing; confirm removes and advances | pass — Escape cancelled; confirm moved revision 9→10 and removed the field |
| 10 | Open the same project as viewer/editor/admin | No write controls for viewer; Access only for admin | pass — [editor](ui/editor-project.png), [viewer](ui/viewer-project.png), [admin](ui/admin-project.png) |
| 11 | Open `/access` directly as a non-admin | Redirect to projects; direct API call returns 403 | pass — redirected to projects; `/v1/identities` returned 403 |
| 12 | Create an identity, revoke it | Token shown once with a warning; revoked token fails | pass — one-time panel with warning; revoked token returned 401; [Access](ui/admin-access.png) |
| 13 | Force 401/403/404/413/503 responses | Code plus matching action; page never blank | pass — 503 amber banner, 404, 403, 401→login, 413 next to the form |
| 14 | Inspect storage, URL, history and console after flows | No secret value anywhere | pass — absent from `sessionStorage`, `localStorage`, URL and console |
| 15 | Tab/Enter/Escape only through login, list, project and form | Every action reachable, focus visible, dialogs close | pass — Tab reaches controls with a visible outline; all inputs labelled; Escape closes dialogs |

Automated evidence: `go test -race ./ui/ ./internal/api/` covers the handler, SPA fallback, headers and untouched API routes; `make test-ui` covers the session, error mapping and role helpers.

## Troubleshooting

- **Blank page**: the browser blocked an asset. Check that every URL is under `/assets/` and that the CSP header matches; the build emits no inline script.
- **The backend logs `ui: run make ui and build with -tags ui`**: the binary was compiled without the `ui` tag. Use `make build-embedded` or the Docker image; a plain `go build` is API-only by design.
- **Deep link returns JSON 404**: the path starts with `/v1`, `/healthz` or `/readyz` and is intentionally not handled by the SPA.
- **401 after a while**: the token was revoked. Sign in again with a new token.
- **503 with `not_ready`**: the cluster is electing a leader; the UI shows a retry banner and the request can be repeated.

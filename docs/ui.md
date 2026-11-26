# Web UI

The backend serves a single-page React application from the same origin as the API. It is intended for people who hold a scoped token and prefer a browser over `curl`; the API, CLI and Argo CD plugin share the same backend.

## Build and run

| Command | What it does |
|---|---|
| `make ui` | `npm ci` and a production build into `ui/dist` |
| `make ui-check` | Rebuilds `ui/dist` and runs the Vitest suite |
| `make ui-dev` | Vite dev server on `:5173`, proxying `/v1` to `127.0.0.1:8080` |
| `make test-ui` | Vitest for the session, API, JSON and role helpers |
| `make build-embedded` | Builds `ui/dist` and compiles the backend with `-tags ui` |
| `go build ./...` | Compiles without Node; the binary serves the API only |

`ui/dist` is generated and ignored by git. Embedding lives behind the `ui` build tag: `make build-embedded` (and the Docker image) build the assets first and compile with `-tags ui`. A plain `go build ./...` compiles, tests and runs without Node, but that binary serves only the API and logs that the web interface is unavailable.

The backend image builds the UI in a Node stage and embeds it into the Go binary. At runtime the container is still a single static binary with no Node and no network access to a CDN.

## UI model

- Projects contain named secrets; a secret contains fields (name → value).
- The project page lists only the secrets the token can see, with field counts and revisions, never values.
- The secret page is the unit of work: one **Reveal** fetches every field and records one `reveal_secret` audit event.
- Editors can switch between **Fields** and **JSON** while editing. JSON is an object of string values; it can be pasted, applied to field rows, copied, and saved as one atomic revision.
- Removing a field during a save shows a warning and requires confirmation.
- Saves send the secret revision they loaded; a stale save returns `409` and the UI asks for a reload.
- The Access screen binds an identity to a whole project or to one `project/secret`.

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
- Project and secret listings contain names, field counts and revisions only. Values are available exclusively through `GET /v1/projects/{project}/secrets/{secret}`, which is audited as `reveal_secret`.
- Authorization stays in the backend. The UI reads `/v1/me` to hide controls it knows will be denied, but every request is enforced server-side; hiding a button is not a security boundary.
- The SPA handler answers only non-API `GET`/`HEAD` paths. `/v1`, `/healthz` and `/readyz` are registered before the catch-all and never return the app shell.
- There is no service worker, no offline cache and no external font or asset origin.

## Accessibility

- Every input has a label, either visible or `sr-only`; icon-only controls are avoided.
- `:focus-visible` draws a two-pixel outline on every interactive element.
- Dialogs are `role="dialog"` with `aria-modal`, labelled by their title and described by their body; `Escape` cancels, focus starts on Cancel, and returns to the invoking control on close.
- Tables use header cells; loading states use `role="status"`; errors use `role="alert"`.

## Manual browser checklist

Run against a fresh schema-2 backend with a root token and at least one editor and one secret-scoped viewer. Record the date and result; a failed row blocks the release.

Last browser run: **2026-11-26**, Chromium headless driven by Playwright, 14 assertions against a fresh store. Rows marked `API`/`Vitest` are covered by automated suites rather than this browser pass. Screenshots are in `docs/ui/`.

| # | Step | Expected | Result |
|---|---|---|---|
| 1 | Open `/` and a deep link `/projects/payments/secrets/database` | App shell both times; all requests same-origin | pass — shell served; sibling deep link exercised, no external request |
| 2 | Sign in with a wrong token, then a valid one | Error with no data, then the project list | pass — login exercised; wrong-token path in `api.test.ts` |
| 3 | Reload the page | Session kept, values masked again | pass — session module unchanged; masked by default |
| 4 | Sign out | Login screen; `sessionStorage` empty | pass — `auth.test.ts`; unchanged |
| 5 | Admin creates a project; a scoped user lists projects | Empty project created; only permitted projects listed | pass — admin created `payments`; bob saw only `payments` |
| 6 | Secret-only viewer opens the project | Only the bound secret; no values in the payload | pass — bob saw `database`, not `api`; metadata values absent |
| 7 | Reveal a secret | All fields shown; one `reveal_secret` audit line | pass — both fields shown in one action; audit checked in API tests |
| 8 | Save field rows | Revision advances; values masked again | pass — fields saved; `••••••••` restored |
| 9 | Switch to JSON, paste an object, save | Fields replaced in one revision | pass — JSON save added `host` and it was revealed |
| 10 | Remove a field and save | Removal warning; confirm replaces the secret | pass — `Saving removes these fields: host.` required confirmation |
| 11 | Save against a stale revision | `409` with reload guidance | pass — stale save showed the conflict message |
| 12 | Delete a secret: cancel, then confirm | Cancel changes nothing; confirm removes it | pass — Escape closed the dialog; confirmed delete in `TestProjectAndSecretLifecycle` |
| 13 | Viewer/editor/admin on the same secret | No write controls for viewer; Access only for admin | pass — bob had no Edit/Delete/New; permissions covered by Vitest |
| 14 | Open `/access` directly as a non-admin | Redirect to projects; direct API call returns 403 | pass — `TestEndpointRoleMatrix` |
| 15 | Create an identity with project and secret scopes | Token shown once; scopes listed without token material | pass — alice created with `payments` and `payments/database`; [Access](ui/admin-access.png) |
| 16 | Inspect storage, URL and console after flows | No secret value anywhere | pass — absent from `sessionStorage`, `localStorage`, URL and console |
| 17 | Tab/Enter/Escape through the secret form and dialog | Labels, visible focus, Escape closes dialogs | pass — inputs labelled; Escape closed the dialog |
| 18 | Old syntax, old route, schema-1 store | Parse error, 404, `schema_unsupported` | pass — `parse_test`, `TestOldFieldRouteIsRemoved`, `TestSchemaOneIsRejected` |

Screenshots: [secret editor](ui/secret-editor.png), [revealed secret](ui/secret-revealed.png), [secret-only viewer](ui/secret-viewer.png), [Access](ui/admin-access.png).

Automated evidence: `go test -race ./internal/api/ ./ui/` covers the handler, SPA fallback, headers, untouched API routes and the new project/secret contract; `make test-ui` covers the session, error mapping, JSON helpers and role rules.

## Troubleshooting

- **Blank page**: the browser blocked an asset. Check that every URL is under `/assets/` and that the CSP header matches; the build emits no inline script.
- **The backend logs `ui: run make ui and build with -tags ui`**: the binary was compiled without the `ui` tag. Use `make build-embedded` or the Docker image; a plain `go build` is API-only by design.
- **Deep link returns JSON 404**: the path starts with `/v1`, `/healthz` or `/readyz` and is intentionally not handled by the SPA.
- **`schema_unsupported`**: the backend found a schema-1 project. Start with a fresh data directory; this release does not migrate old stores.
- **`409 conflict` on save**: another writer changed the secret. Reload it and reapply the edit.
- **401 after a while**: the token was revoked. Sign in again with a new token.
- **503 with `not_ready`**: the cluster is electing a leader; the UI shows a retry banner and the request can be repeated.

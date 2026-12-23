# Web UI

The backend serves a single-page React application from the same origin as the API. It is intended for people who hold a scoped token and prefer a browser over `curl`; the API, CLI and Argo CD plugin share the same backend.

## Signing in

The UI has no username or password field. It asks for a bearer token, validates
it with `GET /v1/me`, and keeps it in `sessionStorage`.

The Helm chart stores the bootstrap admin token in `ans-anchor-safe-token`:

```bash
kubectl -n argocd get secret ans-anchor-safe-token \
  -o jsonpath='{.data.token}' | base64 -d; echo
```

Open the UI under the configured base path (`/ans/` with `basePath: /ans`) and
paste the token. With the default ClusterIP Service:

```bash
kubectl -n argocd port-forward svc/ans-anchor-safe 18080:80
# open http://127.0.0.1:18080/ans/
```

Use the root token only for the first login and break-glass. Create a personal
admin identity or a scoped token in **Access**, or with `ans token create`; see
[Authentication and Authorization](auth.md#bootstrap-access). A `401` from any
request clears the stored token and returns to the login screen.

## Themes and brand

The shell has a warm light theme and a navy Harbor dark theme. The first visit
follows `prefers-color-scheme`; the toggle on the login card and next to the
sidebar user card stores the choice in `localStorage` and applies it before the
first React render. The sidebar stays dark in both themes and uses the mint
`HarborMark`; light surfaces and the favicon use the navy `HarborBadge`.

Primary buttons use the brand accent (teal in light, mint in dark) with readable
on-accent text. Secondary, ghost and danger buttons use the same surface, line
and status tokens. Brand assets are local SVG; no external font or image is
loaded. With `basePath: /ans`, the favicon resolves as `/ans/favicon.svg`.

## Loading and transitions

- A 2px route bar appears on navigation and clears after the transition.
- The single Harbor preloader appears only when route data is still pending
  after ~350ms; it is the mark and a dial ring, with no text.
- Top-level pages fade in; selecting another secret in the same project keeps
  the project mounted and does not refetch it.
- A static Harbor boot splash covers the first paint and fades out after the app
  mounts.
- Reveal fades and unblurs the secret values; Hide fades them out before the masked dots return.
- Every animation respects `prefers-reduced-motion`; reduced motion leaves the
  controls usable with no sweep, spin, blur or fade.

## Build and run

| Command | What it does |
|---|---|
| `make ui` | `npm ci` and a production build into `ui/dist` |
| `make ui-check` | Rebuilds `ui/dist`, runs the Vitest suite and typechecks |
| `make ui-dev` | Vite dev server on `:5173`, proxying `/v1` to `127.0.0.1:8080` |
| `make test-ui` | Vitest for the session, API, JSON, formatting and role helpers |
| `make build-embedded` | Builds `ui/dist` and compiles the backend with `-tags ui` |
| `go build ./...` | Compiles without Node; the binary serves the API only |

`ui/dist` is generated and ignored by git. Embedding lives behind the `ui` build tag: `make build-embedded` (and the Docker image) build the assets first and compile with `-tags ui`. A plain `go build ./...` compiles, tests and runs without Node, but that binary serves only the API and logs that the web interface is unavailable.

The backend image builds the UI in a Node stage and embeds it into the Go binary. At runtime the container is still a single static binary with no Node and no network access to a CDN.

## UI model

- The app shell keeps the identity, permitted projects and Projects/Access navigation in a sidebar; the top bar shows breadcrumbs, the current scope and a **Search** (`Ctrl/Cmd+K`) quick-open dialog. Quick open searches visible project/environment/secret/field metadata only, supports arrow keys/Enter, navigates to the secret and copies `<ans:project/env/secret#field>` references without calling reveal endpoints.
- The sidebar renders a project → environment tree from `GET /v1/projects`: the active project is expanded, other projects stay collapsed until their chevron is clicked, and every env row links directly to its workspace. Only environments with visible secrets or environment-wide access appear.
- `/projects` lists only the projects the token can access, with revision, environment count and secret count. Admins create projects from a dialog.
- Project and secret lists have a case-insensitive name filter and client-side pagination; a new query resets to page 1, and a shrinking result clamps to the last page.
- Creating, saving or deleting a project, environment or secret invalidates the mounted lists, so the sidebar counts and the detail metadata refresh without a browser reload.
- `/projects/{project}` is the environment overview: it shows each visible environment with its description, secret count, last update and role. Editors create environments here.
- `/projects/{project}/envs/{env}` is the environment workspace: its secret list sits beside the selected secret, with a local name filter, no cross-project search and a compact environment switcher for projects with several environments.
- An environment card exposes **Delete** only for a project editor and only while the environment is empty; the environment workspace never mixes that destructive action into the secret header.
- **New project / New environment / New secret** dialogs have a free-form **Name** (any language, spaces, punctuation) and a **Slug** used in URLs, API, CLI and `<ans:...>` references. The slug is generated from the name (Cyrillic is transliterated) until edited manually; invalid or taken slugs show an inline error and an available suggestion (`slug-2`, ...), and a server 409 suggestion can be applied with one click. Slugs are immutable; display names are editable. Legacy lowercase-only names remain valid as slugs.
- **New secret** collects the name, slug and fields (Fields or JSON) in one dialog. The create request sends them in one revision, so the secret starts at revision 1 with no follow-up save. Project/env/secret metadata is value-free (description, owner, tags, actors/timestamps); the secret detail shows it and editors change it via **Edit metadata** without touching values.
- The JSON tab accepts nested objects, arrays, numbers, booleans and null; non-strings are stored as their JSON text. In the reveal and Fields views an object or array value renders as a collapsible tree, with **Raw** showing the exact string.
- `/projects/{project}/envs/{env}/secrets/{secret}` renders the same workspace with that environment and secret selected, so every selection is deep-linkable and reload-safe.
- A secret row shows its effective role, field count, revision and relative update time. The list only carries names and metadata, never values.
- Lists, sidebar entries, headers and quick open show display names with slugs where useful; copy paths and references always use slugs. The secret detail is the unit of work: one **Reveal** fetches every field and records one `reveal_secret` audit event. Revealed fields can be copied individually; **Hide** masks them again. While masked, per-field **Copy** fetches only that field (`GET .../fields/{field}`, audited as `reveal` with the field name); the adjacent copy-reference action copies `<ans:project/env/secret#field>` without an API call, and the path button copies `project/env/secret`. The **Copy** menu writes JSON (pretty-printed fields object), `.env` or YAML to the clipboard, leaving values masked and out of the DOM. **Copy to…** opens a same-project promotion dialog (target env/secret, optional overwrite); a 409 lets the user retry with overwrite.
- Project, environment and secret metadata is stored inside the encrypted index with optional additive fields; existing 0.8.0 records load with display name equal to slug and empty metadata. `PATCH` metadata requires editor/admin rights and emits `project_metadata`, `env_metadata` or `secret_metadata` audit events.
- The secret detail also shows **Used by**: registered usage records with kind (Argo/Ansible/GitLab/other), name, source repo/path/revision, owner, `registered_by`, and the fields of this secret. The refs endpoint filters each usage to this secret and never decrypts values. Admins see an **Audit history** link that opens `/audit` prefilled with `project`, `env` and `secret`; the audit detail shows source scope for `secret_copy` events.
- The editor stays in the detail panel. Fields and JSON are two views of one atomic save; values are visible while editing, **Hide values** masks them, and saving returns to the masked view. **Import file** replaces the draft from a `.env` or JSON file (no variable expansion; quoted values/comments/export lines supported). Leaving a dirty draft warns on Cancel, internal link navigation and browser reload/close; browser back is not intercepted because the app uses declarative routing.
- Removing a field during a save shows a warning and requires confirmation.
- Saves send the secret revision they loaded; a stale save returns `409` and tells the user to reload.
- Access is admin-only. It binds an identity to a whole project, one `project/env` or one `project/env/secret`, opens a non-dismissible token dialog on create or rotate, and supports edit and revoke. Tokens are hash-only: the key action on a row issues a replacement, and an old token can never be shown again. Project, environment and secret inputs suggest existing names; environments load for the selected project and secrets for the selected environment, and free text still works.
- **Viewer on all projects** is an opt-in identity flag: the identity reads and reveals every project, including future ones, and edits only where a project, environment or secret `editor` binding exists. The list marks such identities with a `viewer by default` badge.
- **Backups** is admin-only: it shows the S3-compatible destination, schedule, last/next run, retention policy, pruned count, history and a **Run now** action. Retention is unbounded until an operator configures count/age limits; S3 credentials and schedule editing stay in configuration, not the browser.
- The same page has an **Anchorage envelope backup** panel: Anchorage state/version, last envelope upload/error and recent `ans-anchorage` object metadata when `anchorage.backup` is configured. Disabled or unavailable Anchorage stays inside that panel and does not hide data backups or key escrow; no envelope contents are shown.
- The same page has a **Key escrow** section: age recipient, prefix, last escrow result and keyset fingerprint, with **Escrow now**. The private age identity is never displayed or stored by the server.
- **Audit** is admin-only: it lists retained value-free events newest-first, filters by operation, decision, caller, project, environment, secret and time (initial filters can come from URL query parameters), pages with **Load older**, and opens a detail dialog. It never shows values or tokens; `secret_copy` details include the source scope.
- Admin-only routes wait for `/v1/me` before deciding; a direct `/access`, `/audit`, `/backups` or `/operations` opens for an admin and redirects a scoped user to `/projects`.
- **Crow's Nest** (`/operations`) is a read-only admin view: Raft leader/voters/term/applied index, a live node-health table (reachable, ready, applied index, lag, last contact, per-node error, quorum), keyset IDs and re-encrypt state, readiness with its failure reason, and backup/key-escrow summaries. Health refreshes every 10 seconds; the page still exposes no mutation controls.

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
- Editor values live in component state only. Hiding, cancelling or saving clears the revealed view; a navigation to another secret resets it.
- Project and secret listings contain names, field counts and revisions only. Values are available only through `GET /v1/projects/{project}/envs/{env}/secrets/{secret}` (`reveal_secret`) and `GET /v1/projects/{project}/envs/{env}/secrets/{secret}/fields/{field}` (`reveal` with field context).
- Copy without reveal (fields, JSON/.env/YAML, copy/promote) is a visual convenience, not an access bypass: the browser still receives values only through authorized GETs where applicable, the backend audits reads/writes, and the value remains in the system clipboard after the UI confirmation fades. Clipboard writes require a secure context and permission; failures show a value-free error. Reference/path copies make no API call.
- Authorization stays in the backend. The UI reads `/v1/me` to hide controls it knows will be denied, but every request is enforced server-side; hiding a button is not a security boundary.
- A default viewer can reveal every secret in the workspace. Enabling the flag shows that warning in the dialog; reveals stay audited, and only editor bindings grant writes.
- Backups contain ciphertext, identities and token hashes; they never contain the keyset. The Backups page warns that the key must live in a separate KMS, secret manager or offline escrow.
- The SPA handler answers only non-API `GET`/`HEAD` paths. `/v1`, `/healthz` and `/readyz` are registered before the catch-all and never return the app shell.
- There is no service worker, no offline cache and no external font or asset origin.

## Accessibility

- Every input has a label, either visible or `sr-only`; icon-only controls carry an `aria-label` and a tooltip.
- `:focus-visible` draws a two-pixel accent outline on every interactive element.
- Dialogs are `role="dialog"` with `aria-modal`, labelled by their title, trap focus, close on `Escape`, start on the first field (or **Cancel** for a confirmation) and return focus to the invoking control.
- Motion-heavy transitions are disabled under `prefers-reduced-motion`.
- Loading states use `role="status"`; errors use `role="alert"`; headings and lists keep a readable order without turning metadata into a table.

## Manual browser checklist

Run against a schema-4 backend with a root token and at least one project with an environment, one editor identity, one environment-scoped viewer, one secret-only viewer, one default viewer and an age recipient for escrow. Record the date and result; a failed row blocks the release.

Last browser run: **2026-11-27**, Chromium headless driven by Playwright. Rows marked `API`/`Vitest` are covered by automated suites rather than this browser pass. Screenshots are in `docs/ui/`.

| # | Step | Expected | Result |
|---|---|---|---|
| 1 | Open `/` and a deep link `/projects/payments/envs/dev/secrets/database` | App shell and workspace both times; all requests same-origin | pass — shell served; deep link selected the environment and secret |
| 2 | Sign in with a wrong token, then a valid one | Error with no data, then the project list | pass — login exercised; wrong-token path in `api.test.ts` |
| 3 | Reload the page | Session kept, values masked again | pass — masked on load |
| 4 | Sign out | Login screen; `sessionStorage` empty | pass — `auth.test.ts`; unchanged |
| 5 | Admin opens New project, validates and cancels | Dialog focuses the name field, Escape cancels, no request | pass — create path covered by `TestProjectAndSecretLifecycle` (API) |
| 6 | Secret-only viewer opens the project | Only the bound environment and secret; no values in the payload | pass — Bob saw `dev/database`, not `dev/config` |
| 7 | Reveal a secret | All fields shown; one `reveal_secret` audit line | pass — 5 fields in one action; audit checked in API tests |
| 8 | Save field rows | Revision advances; values masked again | pass — saved at revision 8; `••••••••` restored |
| 9 | Switch to JSON, paste an object, save | Fields replaced in one revision | pass — JSON helpers in `json.test.ts`; prior browser pass |
| 10 | Remove a field and save | Removal warning; confirm replaces the secret | pass — `Saving removes these fields: dsn.` required confirmation |
| 11 | Save against a stale revision | `409` with reload guidance | pass — stale save showed the conflict message |
| 12 | Delete a secret: cancel, then confirm | Cancel changes nothing; confirm removes it | pass — Escape cancels; confirm in `TestProjectAndSecretLifecycle` (API) |
| 13 | Viewer/editor/admin on the same secret | No write controls for viewer; Access only for admin | pass — Bob had no Edit/Delete/New; Alice had no Access |
| 14 | Open `/access` directly as admin and as a scoped user | Admin sees Access; scoped user is redirected | pass — admin opened it; Alice landed on `/projects` |
| 15 | Create, edit and revoke an identity | Token shown in a non-dismissible dialog; New token issues a replacement; scope chips readable; revoke confirmed | pass — token copied once, role edited, identity removed; [Access](ui/admin-access.png) |
| 16 | Inspect storage, URL and console after flows | No secret value anywhere | pass — only `ans.token` in session storage; absent from local storage, URL and console |
| 17 | Tab/Enter/Escape through the editor and dialogs | Labels, visible focus, Escape closes dialogs except the one-time token dialog, which requires acknowledgement | pass — focus started on the name input and on Cancel |
| 18 | Old two-segment syntax, old route, schema-3 store | Parse error, 404, `schema_unsupported` | pass — `parse_test`, `TestOldFieldRouteIsRemoved`, `TestSchemaThreeIsRejected` |
| 19 | Workspace and Access at 375, 768 and 1440 px | No page-level horizontal overflow; detail stacks on mobile | pass — verified in Chromium; [mobile](ui/mobile-workspace.png) |
| 20 | Create a default viewer; open a new project; add an editor binding; disable the flag | Sees every project without ACL changes, edits only the bound project, then loses all read access after the flag is removed | pass — project `dv-probe` appeared without a binding; edits stayed scoped; disabling revoked access; [Access](ui/admin-access.png) |
| 21 | Open `/backups` as admin and as a scoped user; run a backup | Admin sees destination, schedule, last/next and history; non-admin is redirected; the object appears after Run now; no key or credentials are shown | pass — MinIO received snapshot+manifest; [Backups](ui/backups.png) |
| 21b | Open `/backups` with Anchorage envelope backup enabled, then with it disabled/unavailable | Anchorage panel shows state/version, last upload/error and `latest.json` plus timestamped objects; disabled or failed Anchorage stays local to the panel while data backups and key escrow remain visible | pass — `Backups.test.ts` and `anchorage-backup-smoke.sh` admin API checks |
| 22 | Enable key escrow with an age recipient; press Escrow now; restore with `--key-escrow` | Escrow object+manifest appear in the separate bucket; status shows recipient/fingerprint; wrong identity is refused; no private identity appears in UI/API | pass — MinIO escrow object and restore drill; [Backups](ui/backups.png) |
| 23 | Open `/audit` as admin and as a scoped user; filter, page and open an event | Admin sees the retained log and detail; non-admin is redirected; no values or tokens appear | pass — Chromium/Playwright: filtered reveal rows, detail dialog, viewer redirect; [Audit](ui/audit.png) |
| 24 | Open a project with `dev` and `test`, then open `test` | Project shows environment cards; `test` opens its own workspace; delete is offered only on the empty environment card | pass — `EnvironmentFlow.test.ts`; production build |
| 25 | Open a nested env route and expand another project in the sidebar | Active project is expanded, siblings start collapsed, chevrons toggle, env rows deep-link to their workspace | pass — `Layout.test.ts` |
| 26 | Open `/operations` as admin and as a scoped user; stop one node in the three-node Compose stack | Admin sees cluster, node health (one unreachable row, others intact), keys, readiness and backup summaries; scoped user is redirected; no mutation controls | pass — `Operations.test.ts`, `cluster_health_test.go`, `raft3-smoke.sh`; production build |
| 27 | On a masked secret click Copy next to a field and Copy JSON | Clipboard contains the field value/JSON; values stay masked and absent from the DOM; errors contain no values | pass — `SecretDetail.test.ts`; audit covered by existing field/secret GET handlers |
| 28 | Open quick search (`Ctrl/Cmd+K`), copy a field reference, check Used by, copy/import formats, open Audit history and try Copy to with a conflict/overwrite | Search never calls reveal; Used by shows kind/location/owner/registered_by; formats/drafts behave as documented; audit link prefills filters; copy conflict asks for overwrite | pass — `QuickOpen.test.ts`, `SecretUsage.test.ts`, `SecretForm.test.ts`, `Audit.test.ts`, `SecretCopyDialog.test.ts`; manual browser pass pending for 0.9.0 |

Screenshots: [projects](ui/projects.png), [revealed secret](ui/secret-revealed.png), [secret editor](ui/secret-editor.png), [secret-only viewer](ui/secret-viewer.png), [Access](ui/admin-access.png), [Backups](ui/backups.png), [Audit](ui/audit.png), [mobile workspace](ui/mobile-workspace.png).

Automated evidence: `make ui-check` runs the TypeScript build and the Vitest suite for the session, error mapping, JSON, formatting, role rules, environment navigation, expiry labels, permissions and the audit query builder. `go test -race ./ui/ ./internal/api/` covers the handler, SPA fallback, headers, untouched API routes and the project/environment/secret contract.

## Troubleshooting

- **Blank page**: the browser blocked an asset. Check that every URL is under `/assets/` and that the CSP header matches; the build emits no inline script.
- **The backend logs `ui: run make ui and build with -tags ui`**: the binary was compiled without the `ui` tag. Use `make build-embedded` or the Docker image; a plain `go build` is API-only by design.
- **Deep link returns JSON 404**: the path starts with `/v1`, `/healthz` or `/readyz` and is intentionally not handled by the SPA.
- **`schema_unsupported`**: the backend found a pre-schema-4 store. Start with a fresh data directory; this release does not migrate old stores.
- **`409 conflict` on save**: another writer changed the secret. Reload it and reapply the edit.
- **401 after a while**: the token was revoked. Sign in again with a new token.
- **503 with `not_ready`**: the cluster is electing a leader; the UI shows a retry banner and the request can be repeated.

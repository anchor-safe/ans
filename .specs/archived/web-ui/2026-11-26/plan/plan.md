# Anchor Safe: Embedded Web UI Plan

## Phase Contract

Inputs: `spec.md`, constitution. Outputs: `plan.md`. Stop if: intent cannot be implemented without inventing requirements — not the case.

## Goal

Ship a React single-page app built by Vite, embedded into the Go binary, served from `/` behind a strict CSP, talking only to the existing `/v1` API. The Go side adds one static handler and route fallback; the API is unchanged.

## MVP Slice

- Serve the app shell, log in with a token, list permitted projects, reveal and reveal-mask (`AC-001`..`AC-005`).
- Field editing and the Access screen follow once the shell and auth are proven.

## First Validation Path

```bash
make ui && go run ./cmd/ans-backend --data-dir /tmp/ans-ui --key-file /tmp/ans-ui/keys/master.key --token dev-token-0123456789
# open http://127.0.0.1:8080/, paste the token, add a field
go test -race ./ui/... ./internal/api/...
```

## Scope

- `ui/` Vite project (React, TypeScript, Tailwind) with build output generated at image build time.
- Go embed and a static handler with SPA fallback, CSP and cache headers.
- Token session handling, typed API client, role-aware screens, Access screen.
- Makefile, Docker and CI integration for the UI build.
- Documentation for local development and the security model.

## Performance Budget

- Initial bundle under 250 KB gzip, first contentful paint under one second on a local backend.
- No external network requests at runtime; no service worker.

## Implementation Surfaces

- `ui/` — new Vite project: `package.json`, `vite.config.ts`, `tsconfig.json`, `index.html`, `src/`.
- `ui/embed.go`, `ui/handler.go` — new Go package: embedded `dist`, SPA fallback, headers.
- `internal/api/router.go`, `cmd/ans-backend/main.go` — mount the UI handler at `/` without touching `/v1`.
- `Makefile` — `ui`, `ui-check`, `ui-dev` targets.
- `deploy/backend/Dockerfile` — Node stage that builds the UI before `go build`.
- `docs/ui.md`, `README.md` — development and security notes.

## Bootstrapping Surfaces

- No frontend exists and the backend serves no UI today; `ui/dist` must exist for `go:embed`, and the router needs one catch-all after the API routes.

## Architecture Impact

- The backend gains a second public surface: static assets and the app shell. API semantics are unchanged.
- A Node toolchain joins the build; the runtime stays a single static binary.
- CSP and security headers apply to UI responses while `/v1` keeps `no-store`; deep links are client-side and must not shadow API routes.

## Acceptance Approach

- AC-001 -> Go handler tests: index at `/`, deep link fallback, no external URLs in the built HTML; browsers log only same-origin.
- AC-002 -> login screen test with the API stub: wrong token shows an error, right token lists projects.
- AC-003 -> session storage test: reload keeps the token, logout clears storage and returns to login.
- AC-004 -> project list rendering test with two roles and an empty response.
- AC-005 -> reveal flow: masked by default, value after click, audit line with the caller.
- AC-006 -> form test: create and replace, API validation error rendered next to the field.
- AC-007 -> delete dialog: confirm removes, cancel no-op.
- AC-008 -> role-aware render test from `/v1/me`: viewer, editor, admin.
- AC-009 -> Access screen: list, create with binding, one-time token panel, revoke.
- AC-010 -> direct Access route and direct identity API call for a non-admin.
- AC-011 -> error mapping table test 401/403/404/413/503.
- AC-012 -> storage/URL/console inspection after the flows.
- AC-013 -> handler tests for `/v1`, `/healthz`, `/readyz` unchanged.
- AC-014 -> keyboard pass and DOM label assertions.
- AC-015 -> loading/empty/error state tests per screen.

## Data and Contracts

- No data-model or API change; the UI persists only the token in `sessionStorage` and consumes `/v1/me`, projects, fields and identities.
- New UI contract: client routes `/`, `/projects/:project`, `/access`; the server returns the app shell for unknown non-API GET paths.
- Headers on UI responses: `Content-Security-Policy` (self only), `X-Content-Type-Options`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`.

## Implementation Strategy

- DEC-001 React + Vite + TypeScript instead of a hand-rolled vanilla app
  Why: the product needs a production UI with components and routing; the user chose React explicitly.
  Tradeoff: a Node toolchain and an npm dependency tree inside the service that renders secrets.
  Affects: `ui/`, Docker, CI.
  Validation: AC-001..AC-015.

- DEC-002 Tailwind plus a small in-repo component set; no component framework
  Why: a coherent production look without a large runtime or a second design system.
  Tradeoff: dialog, focus and table behaviour are ours to get right; covered by the keyboard AC.
  Affects: `ui/src/components`.
  Validation: AC-014.

- DEC-003 Embed `ui/dist` behind the `ui` build tag; `ui/dist` is generated and ignored by git
  Why: generated files stay out of Git while plain `go build` and `go test` still work without Node.
  Tradeoff: an untagged build serves the API only; Docker and `make build-embedded` set `-tags ui`.
  Affects: `ui/embed.go`, `ui/stub.go`, `.gitignore`, `Makefile`, Docker.
  Validation: AC-001, `make build-embedded`, Docker build.

- DEC-004 `go:embed` of `ui/dist` in the `ui` package with a dedicated handler
  Why: one binary, no file server sidecar, no CDN.
  Tradeoff: assets are compiled in; changing UI requires a rebuild.
  Affects: `ui/embed.go`, `ui/handler.go`.
  Validation: AC-001.

- DEC-005 Serve the SPA from a catch-all registered after the API routes
  Why: deep links must work while `/v1`, `/healthz` and `/readyz` keep their behaviour.
  Tradeoff: the fallback must distinguish assets from client routes and must never answer API paths.
  Affects: `internal/api/router.go`, `cmd/ans-backend/main.go`.
  Validation: AC-001, AC-013.

- DEC-006 Token in `sessionStorage`
  Why: reload keeps the session, the token is tab-scoped, and no cookie or CSRF surface is added.
  Tradeoff: any XSS can read it; mitigated by a strict CSP and no raw HTML injection.
  Affects: `ui/src/auth.ts`, `ui/handler.go`.
  Validation: AC-003, AC-012.

- DEC-007 Typed fetch client with a global 401 handler and a small `useApi` hook
  Why: the API is small; a data-fetching library would add weight without changing behaviour.
  Tradeoff: loading/error state is hand-rolled per screen.
  Affects: `ui/src/api.ts`, `ui/src/hooks`.
  Validation: AC-011, AC-015.

- DEC-008 Strict CSP and security headers on UI responses only
  Why: the page renders secrets; scripts and styles must come only from the binary.
  Tradeoff: no inline style or script shortcuts; all assets must be bundled.
  Affects: `ui/handler.go`.
  Validation: AC-001, AC-012.

- DEC-009 Access screen drives the existing identity endpoints; token shown once
  Why: admins need the full flow in the browser, and the API already owns the rules.
  Tradeoff: one more screen and its own error states.
  Affects: `ui/src/pages/access`.
  Validation: AC-009, AC-010.

- DEC-010 Handler tests plus a manual browser checklist; no browser automation yet
  Why: the Go handler is the security-relevant part and is cheap to test; UI flows are verified manually.
  Tradeoff: regressions in rendering need a human; a Playwright suite is a later feature.
  Affects: `ui/handler_test.go`, docs checklist.
  Validation: AC-001..AC-015 with manual evidence.

- DEC-011 Vite dev server proxies `/v1` to the running backend
  Why: fast iteration without rebuilding the binary.
  Tradeoff: two processes in development; documented in `docs/ui.md`.
  Affects: `ui/vite.config.ts`, Makefile.
  Validation: local development check.

- DEC-012 No service worker, no offline mode, no external fonts
  Why: offline caching of a secrets UI is a liability, and external fonts violate the air-gap requirement.
  Tradeoff: no installable app; fonts are system fonts.
  Affects: `ui/`.
  Validation: AC-001.

## Incremental Delivery

### MVP (First Value)

- Embed + handler + fallback + headers; login; project list; project view with reveal.
- Covers AC-001..AC-005, AC-011, AC-012, AC-013.

### Iterative Expansion

1. Field create/replace/delete with validation and confirmation -> AC-006, AC-007.
2. Role-aware controls -> AC-008.
3. Access screen plus states, keyboard polish, docs and Docker/CI -> AC-009, AC-010, AC-014, AC-015.

## Sequencing Notes

- Handler and embed first with a placeholder build; the API surface is already stable.
- Auth before screens: every screen needs the token.
- Role-aware rendering after the basic flows, so the role rules are visible against real data.
- Docker/CI last: wire the tagged embedded build once the UI stabilizes.

## Risks

- npm supply chain in the secrets path — pin the lockfile, keep the dependency list minimal, review additions.
- XSS reading the session token — strict CSP, no raw HTML, no third-party scripts.
- Untagged build without UI — Docker and `make build-embedded` set `-tags ui`; a plain `go build` reports `ErrNotBuilt` and serves the API only.
- Deep link fallback shadowing the API — handler tests for `/v1`, `/healthz`, `/readyz`.
- Bundle growth — a size budget in CI.
- Accessibility regressions — the keyboard AC and native dialog behaviour.

## Rollout and Compatibility

- Additive: the API, CLI and Argo plugin are unchanged; a deployment without UI assets still works.
- Docker always builds the UI and compiles with `-tags ui`, so the shipped binary is reproducible.
- Monitoring: static response errors, CSP violations reported by browsers if collected.

## Validation

- `go test -race ./ui/... ./internal/api/...` for the handler and route fallback.
- Vitest for pure helpers: token storage, error mapping, binding formatting.
- `make ui-check` for a clean UI build plus the Vitest suite.
- Manual browser pass per the checklist in `docs/ui.md`.
- Covers AC-001..AC-015 and DEC-001..DEC-012.

## Constitution Compliance

- No conflicts. Static assets embedded in `ans-backend`, no external origins, backend remains the authorization boundary, and no secret value is persisted in the browser.

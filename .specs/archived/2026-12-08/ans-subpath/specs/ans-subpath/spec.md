# Runtime Base Path for the UI and API

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md, cmd/module-context/context.md, ui/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: serve the ans UI and `/v1` API under a runtime `basePath` (for example `/ans`) so Ingress or Gateway API can route a subpath without rewriting; health/readiness/metrics stay at the root.
- Out of scope: serving the API under a different hostname, changing Argo CD's own rootpath, gateway/certificate provisioning, and per-path auth scopes.

## Goal

Operators can set `basePath: /ans` in the chart and expose `https://host/ans` through an Ingress or HTTPRoute without rewrite annotations. Browsers load assets and call `/ans/v1`, the Go router serves that prefix, and the in-cluster plugin uses the same base URL. Leaving `basePath` empty preserves today's root behavior.

## Context

- The API router currently mounts `/v1` at the root; `ui.Handler` serves `/`, `/assets` and client routes at the root.
- The UI fetches absolute `/v1/...`; Vite builds assets with base `/`.
- The chart's repo-server patch points `ANS_BACKEND` at the Service root.
- Ingress/HTTPRoute can route `/ans`, but without app support the browser still requests `/assets` and `/v1` at the root.
- Health, readiness and metrics must stay at the root for probes and scraping.

## Requirements

- RQ-001 Add `basePath` config (`ANS_BASE_PATH`/`--base-path`), normalize it to empty or a clean leading-slash path, and reject `..`, queries, fragments and repeated slashes.
- RQ-002 Mount the authenticated `/v1` router under `<basePath>/v1`; keep `/healthz`, `/readyz` and `/metrics` at the root.
- RQ-003 `ui.Handler` serves index/assets/client routes under the base path, injects `<base href="<basePath>/">`, and allows that base in CSP.
- RQ-004 UI assets are relative; the API client and React Router use the injected base path. Empty base preserves current URLs.
- RQ-005 The chart exposes `basePath`, passes it to the backend, includes it in the sidecar `ANS_BACKEND`, and documents Ingress/HTTPRoute paths without rewrite.
- RQ-006 Existing root behavior, tests, plugin registration and refresh remain compatible.

## Non-Goals

- Argo CD UI rootpath; this chart does not manage Argo CD.
- Automatic Ingress rewrite/filter generation for legacy clients.
- Changing the health endpoint paths.

## Acceptance Criteria

### AC-001 API under base path

- **Given** `basePath=/ans`
- **When** a client calls `/ans/v1/projects`
- **Then** it reaches the normal authenticated API; `/v1/projects` returns 404; `/healthz`, `/readyz` and `/metrics` still work at the root.
- Evidence: API tests with `Options.BasePath=/ans`.

### AC-002 UI under base path

- **Given** `basePath=/ans`
- **When** a browser requests `/ans/`, `/ans/assets/app.js` or `/ans/projects/payments`
- **Then** the index (with `<base href="/ans/">`), the asset and the app shell are served; a path outside `/ans` is 404.
- Evidence: UI handler tests.

### AC-003 UI client and router

- **Given** the injected base path
- **When** the UI starts
- **Then** React Router uses that basename and API requests are prefixed with it; empty base keeps `/v1` and `/` unchanged.
- Evidence: UI unit tests and production build.

### AC-004 Chart and plugin wiring

- **Given** `basePath: /ans`
- **When** the chart renders
- **Then** `ANS_BASE_PATH=/ans` reaches the backend and the repo-server sidecar's `ANS_BACKEND` ends with `/ans`; Ingress/HTTPRoute examples route `/ans` without rewrite.
- Evidence: Helm render tests and docs.

### AC-005 Regression safety

- **Given** the full suite
- **When** the package is complete
- **Then** root-path behavior, plugin token bootstrap, networking, leak/restore/raft/e2e expectations still pass.
- Evidence: `go test -race ./...`, `go vet`, `staticcheck`, `govulncheck`, `helm lint`, UI tests/build.

## Assumptions

- Health/metrics stay at the pod root; Ingress exposes only the base path.
- The base path is a single clean prefix, not a regex or nested routing scheme.
- The UI remains a SPA; client-side routes live under the same base path.

## Open Questions

- none

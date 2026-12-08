# Base Path Tasks

## Phase Contract

Inputs: `spec.md`, constitution, module contexts for `internal/api`, `cmd`, `ui`, `deploy/helm`.
Outputs: runtime base path for the UI/API, chart wiring, tests and docs.
Stop if: health endpoints would have to move or a rewrite-only solution is required.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/config`, `cmd/ans-backend/main.go` | T1.1 |
| `internal/api/router.go`, `internal/api/*_test.go` | T1.2 |
| `ui/handler.go`, `ui/embed.go`, `ui/stub.go` | T2.1 |
| `ui/src/api.ts`, `ui/src/App.tsx`, `ui/vite.config.ts` | T2.2 |
| `deploy/helm` | T3.1 |
| tests/docs | T1.2, T2.1, T2.2, T3.1, T4.1, T4.2 |

## Implementation Context

- MVP Goal: a runtime `basePath` that serves UI and `/v1` under one prefix while health/metrics stay at `/`.
- Acceptance Boundaries: AC-001 — AC-005.
- Key Rules:
  - Empty base path is byte-for-byte compatible with today's root URLs.
  - Health/metrics never move; Ingress exposes only the app base path.
  - The plugin and CLI use the same base URL as the external client.
- Data/Domain Invariants:
  - Base path is normalized once; no `..`, query, fragment, double slash or trailing slash.
  - UI assets are relative and resolve through an injected `<base>`.
- Contracts/Protocols:
  - `ANS_BASE_PATH` / `--base-path`; empty or `/` means root.
  - API: `<base>/v1`; UI: `<base>/`, `<base>/assets`, `<base>/<client-route>`.
  - Chart: `basePath`, backend env, sidecar `ANS_BACKEND` suffix.
- Proof Signals: config/API/UI tests, `npm test`/build, Helm render, full Go suite.
- Out of Scope: Argo CD rootpath, gateway provisioning, rewrite filters.

## Phase 1: Config and API

- [x] T1.1 Add `BasePath` config with `ANS_BASE_PATH`/`--base-path`, normalization/validation, redaction and tests. Touches: internal/config/config.go, internal/config/config_test.go, cmd/ans-backend/main.go
      Proof: test internal/config/config_test.go TestBasePathNormalization
- [x] T1.2 Mount the authenticated `/v1` router under the base path and pass the base to `api.Options`/UI; prove `/ans/v1` works and root `/v1` is 404 while health/metrics stay root. — Touches: internal/api/router.go, internal/api/api_test.go, internal/api/metrics_test.go, internal/api/basepath_test.go
      Proof: test internal/api/basepath_test.go TestAPIBasePath

## Phase 2: UI Base Path

- [x] T2.1 Add base-aware UI handler: strip the prefix for assets/client routes, inject `<base>`, allow it in CSP, and keep root behavior. Touches: ui/handler.go, ui/handler_test.go, ui/embed.go, ui/stub.go
      Proof: test ui/handler_test.go TestBasePathServing
- [x] T2.2 Make Vite assets relative and UI API/Router base-aware from the injected `<base>`. Touches: ui/vite.config.ts, ui/src/api.ts, ui/src/App.tsx, ui/src/base.ts, ui/src/base.test.ts
      Proof: test ui/src/base.test.ts appBasePath

## Phase 3: Chart Wiring

- [x] T3.1 Add `basePath` values, backend env, sidecar `ANS_BACKEND` suffix, and Ingress/HTTPRoute docs/examples for a no-rewrite subpath. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml, deploy/helm/templates/repo-server-patch.yaml, deploy/helm/templates/NOTES.txt, docs/runbook.md, deploy/helm/module-context/context.md
      Proof: code deploy/helm/templates/backend-statefulset.yaml

## Phase 4: Validation

- [x] T4.1 Run Go tests/vet/staticcheck/govulncheck, UI tests/build, Helm lint/render/kubeconform, and focused base-path tests; record proofs. — Touches: internal/config/config_test.go, internal/api/basepath_test.go, ui/handler_test.go, ui/src/base.test.ts, test/helm/subpath.sh, test/helm/networking.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 go test -race ./...
- [x] T4.2 Update module contexts, `REPOSITORY_MAP.md` if needed, and changelog fragments. Touches: internal/api/module-context/context.md, cmd/module-context/context.md, ui/module-context/context.md, internal/config/module-context/context.md, deploy/helm/module-context/context.md, internal/api/module-context/changelog/, cmd/module-context/changelog/, ui/module-context/changelog/, internal/config/module-context/changelog/, deploy/helm/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T4.1
- AC-002 -> T2.1, T2.2, T4.1
- AC-003 -> T2.2, T4.1
- AC-004 -> T3.1, T4.1
- AC-005 -> T4.1, T4.2

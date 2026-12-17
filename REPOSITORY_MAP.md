# Repository Map

## Modules & Context

- `internal/` — backend core: model/crypto, bbolt/Raft storage, HTTP API, audit, backups, escrow, restore — `internal/module-context/context.md`, `internal/module-context/changelog/`
- `internal/api/` — `/v1` routes, bearer/session auth, users, write change hooks, reference registration — `internal/api/module-context/context.md`, `internal/api/module-context/changelog/`
- `internal/authn/` — local users, Argon2id credentials, lockout and login sessions — `internal/authn/module-context/context.md`, `internal/authn/module-context/changelog/`
- `internal/metrics/` — Prometheus registry and value-free backend metrics — `internal/metrics/module-context/context.md`, `internal/metrics/module-context/changelog/`
- `internal/store/` — `Store`/`AuditStore`/`ReferenceStore` contracts, users/sessions persistence and shared test backend — `internal/store/module-context/context.md`, `internal/store/module-context/changelog/`
- `internal/store/raft/` — replicated FSM, Raft node and store adapter — `internal/store/raft/module-context/context.md`
- `internal/store/refindex/` — application/field reference buckets and index export — `internal/store/refindex/module-context/context.md`, `internal/store/refindex/module-context/changelog/`
- `internal/anchorage/` — keyset custody service: encrypted envelope, moored/underway, peer tow and lifeboat — `internal/anchorage/module-context/context.md`, `internal/anchorage/module-context/changelog/`
- `internal/store/backupdoc/` — streaming schema-3 backup document writer — `internal/store/backupdoc/module-context/context.md`, `internal/store/backupdoc/module-context/changelog/`
- `internal/refresh/` — targeted debounced Argo hard refresh, reconciliation and audit — `internal/refresh/module-context/context.md`, `internal/refresh/module-context/changelog/`
- `internal/resolve/` — reference grammar, operations and batch resolution — `internal/resolve/module-context/context.md`
- `internal/generate/` — Helm, Kustomize and plain-YAML rendering — `internal/generate/module-context/context.md`
- `internal/client/` — typed HTTP client shared by CLI and filter — `internal/client/module-context/context.md`
- `internal/config/` — precedence, validation and redaction — `internal/config/module-context/context.md`
- `internal/audit/` — value-free audit events and retention — `internal/audit/module-context/context.md`
- `cmd/` — `ans-backend` and `ans` wiring, flags and exit codes — `cmd/module-context/context.md`, `cmd/module-context/changelog/`
- `ui/` — embedded React SPA and HTTP serving — `ui/module-context/context.md`
- `deploy/helm/` — backend/plugin chart and refresh configuration — `deploy/helm/module-context/context.md`, `deploy/helm/module-context/changelog/`
- `deploy/plugin/` — CMP definition and plugin image contents — `deploy/plugin/module-context/context.md`
- `test/` — leak/restore/raft/audit/filter proofs and kind refresh e2e — `test/module-context/context.md`, `test/module-context/changelog/`
- `contrib/ansible/` — Ansible lookup plugin calling `/v1/resolve` — `contrib/ansible/module-context/context.md`, `contrib/ansible/module-context/changelog/`
- `examples/cli/` — runnable substitution demo (no context — run /spk-module-context examples/cli)
- `examples/gitlab-ci/` — single-job GitLab CI render/apply example (docs/examples only)
- `examples/ansible/` — example Ansible playbook/template for the ans lookup plugin (docs/examples only)

## Entry Points

- `cmd/ans-backend/main.go` — backend process: config, store/key bootstrap, API server, refresh wiring, graceful shutdown, offline restore
- `cmd/ans-backend/anchorage.go` — `ans-backend anchorage` keyset custody mode (file envelope, HTTP API, peer tow)
- `cmd/ans/main.go` — CLI root: cobra commands, flags and exit codes
- `internal/api/router.go` — API router, middleware and route table
- `internal/authn/password.go` — Argon2id hashing, policy and temporary passwords
- `deploy/plugin/plugin.yaml` — Argo CD CMP sidecar definition
- `deploy/backend/Dockerfile`, `deploy/plugin/Dockerfile` — container builds

## Cross-Cutting

- `.speckeep/` — SpecKeep constitution, rules, templates and scripts
- `AGENTS.md` — agent workflow contract
- `Makefile` — build, verify, refresh test and image targets
- `deploy/compose/` — local single-node and three-node Raft environments
- `test/e2e-kind/` — kind + Argo CD end-to-end script and demo app
- `docs/` — operations, Argo integration and runbooks
- `.github/workflows/` — CI and release pipelines

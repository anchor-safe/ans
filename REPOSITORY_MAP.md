# Repository Map

## Entry Points

- `cmd/ans-backend` — HTTP API process: config, key bootstrap, bbolt store, chi router and offline restore subcommand
- `cmd/ans` — CLI: `set`, `get`, `delete`, `projects`, `secrets`, `fields`, `project`, `secret`, `token`, `resolve`, `generate`

## Top-Level Code

- `internal/model` — schema-3 index and per-secret documents, typed AAD, validation
- `internal/store` — `Store` contract and sentinel errors
- `internal/store/storetest` — reusable `Store` contract suite and an in-memory reference store
- `internal/store/bbolt` — bbolt adapter with the file lock and store metadata
- `internal/store/raft` — replicated FSM, Raft node wrapper and Store adapter
- `internal/crypto` — Tink keyset lifecycle and encrypt/decrypt with AAD
- `internal/config` — viper precedence and redacted startup summary
- `internal/authz` — scoped identities, project/secret roles and authorization decisions
- `internal/audit` — JSON audit events and token fingerprinting
- `internal/backup` — logical snapshot document, manifest, archive, S3 client, service and scheduler
- `internal/keyescrow` — age-wrapped keyset escrow, manifest, service and restore unlock
- `internal/restore` — offline backup verification and import into bbolt/Raft FSM
- `internal/api` — chi router, auth, project/secret/field handlers, resolve, backups, error model
- `internal/client` — typed HTTP client shared by the CLI and the filter
- `internal/resolve` — reference grammar, operations, YAML validation, annotation scope, batch resolution
- `internal/generate` — source detection and rendering (Helm, Kustomize, plain YAML)
- `deploy/helm` — chart: backend, PVCs, token Secret, CMP ConfigMap, repo-server patch
- `ui/` — React SPA source, committed Vite build output and the embedded HTTP handler
- `deploy/backend` — backend image (API, Raft node, FSM)
- `deploy/plugin` — CMP definition and the plugin image (ans + helm + kustomize)
- `deploy/compose` — local single-node and three-node Compose environments; the three-node file is test-only (plaintext peers)
- `test/leak` — proof that plaintext never reaches disk, logs or audit
- `test/restore` — backup/restore drill
- `test/raft` — node data-directory restore drill for the replicated store
- `test/token-lifecycle` — live create/expire/rotate drill for identity tokens
- `test/audit` — replicated audit failover, retention and restore drill
- `test/filter` — filter golden files, stub-backend integration, plugin discovery guard
- `test/e2e-kind` — manual kind + Argo CD end-to-end script and demo app
- `examples/cli` — runnable `project/secret#field` substitution demo

## Key Paths

- `internal/model/model.go` — `Record`, `Index`, `SecretMeta`, `SecretDocument`, name/ID regexes, size limits, typed AAD
- `internal/store/bbolt/bbolt.go` — `Open`, lock handling, `meta`/`projects`/`secrets` buckets, transactional index+secret writes
- `internal/store/raft/fsm.go` — replicated commands, meta and CAS apply
- `internal/store/raft/node.go` — Raft node, TLS stream layer, snapshots
- `internal/store/raft/store.go` — `Store` adapter with one-leader batch reads and transactional writes
- `internal/crypto/crypto.go` — `LoadOrCreate`, `Load`, `Create`, `Encrypt`, `Decrypt`
- `internal/api/router.go` — `Options`, `New`, route table
- `internal/backup/document.go` — logical snapshot document and validation
- `internal/keyescrow/age.go` — age wrap/unwrap and key fingerprints
- `internal/restore/restore.go` — verify and import a backup into a fresh data directory
- `internal/api/projects.go`, `internal/api/secrets.go` — project and secret lifecycle, filtered reads, atomic secret save
- `internal/resolve/parse.go` — scanner, reference grammar, operations parsing
- `internal/resolve/ops.go` — operation registry and application
- `internal/resolve/resolve.go` — batch orchestration and typed errors
- `internal/resolve/annotations.go` — annotation-scoped generic tokens
- `internal/generate/generate.go` — `Detect`, `Render`
- `internal/client/client.go` — `PutField`, `GetField`, `DeleteField`, `ListProjects`, `GetProject`, `Resolve`
- `cmd/ans/config.go` — CLI configuration precedence
- `cmd/ans/resolve.go`, `cmd/ans/generate.go` — filter subcommands
- `cmd/ans/set.go`, `cmd/ans/projects.go` — composite references, project/secret commands
- `ui/handler.go` — SPA handler: embed, route fallback, CSP and cache headers
- `ui/src/main.tsx` — SPA entry point
- `deploy/plugin/plugin.yaml` — CMP definition
- `deploy/helm/templates/repo-server-patch.yaml` — sidecar patch rendered as a ConfigMap
- `deploy/compose/docker-compose.raft3.yml` — local three-node Raft test cluster
- `deploy/compose/raft3-smoke.sh` — bootstrap/failover/rejoin drill for that cluster
- `test/token-lifecycle/drill.sh` — live token expiry/rotation drill
- `test/audit/drill.sh` — live audit append/filter/pagination/restart drill

## Where To Edit

- On-disk format, validation or AAD — `internal/model`
- Storage backend — `internal/store` (contract), `internal/store/bbolt` (single node) and `internal/store/raft` (replicated)
- Replication, leadership or snapshots — `internal/store/raft`
- Key handling or encryption — `internal/crypto`
- HTTP contract, status codes, error codes — `internal/api`
- Reference grammar, operations, annotation scope — `internal/resolve`
- Source detection or renderer invocation — `internal/generate`
- CLI behavior and configuration — `cmd/ans` and `internal/client`
- Runnable substitution examples — `examples/cli` and `test/filter/testdata`
- Argo packaging, CMP config or sidecar patch — `deploy/plugin`, `deploy/helm`
- UI screens, routing or styling — `ui/src`; UI serving and headers — `ui/handler.go`
- Container images — `deploy/backend`, `deploy/plugin`
- Audit event schema — `internal/audit`

## Modules & Context

- `internal/` — backend packages, data flow and contracts — see `internal/CONTEXT.md`
- `internal/backup`, `internal/keyescrow`, `internal/restore` — S3 snapshots, key escrow and offline restore — see `internal/CONTEXT.md`
- `cmd/` — binary entrypoints, flags and exit codes — see `cmd/CONTEXT.md`
- `test/` — cross-package leak and restore proofs — see `test/CONTEXT.md`
- `internal/store/raft` — replicated FSM, node and store adapter — see `internal/store/raft/CONTEXT.md`
- `ui` — embedded React SPA, token session, roles and serving — see `ui/CONTEXT.md`
- `internal/resolve`, `internal/generate`, `deploy/helm`, `deploy/plugin` — newer modules without `CONTEXT.md` yet (run `/spk-module-context <path>`)

## Excluded

- `.speckeep/**`, `.specs/**`, `.git/**`, `bin/**`, `data/**`, `devkeys/**`, `docs/**` — excluded from indexing

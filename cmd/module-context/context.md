# cmd — Anchor Safe binaries

## Purpose

Two entrypoints: the backend process and the operator CLI. They contain wiring and presentation only; all behavior lives in `internal/`.

## Responsibilities

- `ans-backend`: parse configuration, open the store, load or create the key, build the API server, serve HTTP, shut down gracefully.
- `ans`: build an HTTP client from flags/environment, run one command, map errors to exit codes. `ans-backend key rotate|info|retire` manages the offline keyset.
- Does not own: validation rules, crypto, storage, HTTP semantics — those are in `internal/`.

## How it works

- `ans-backend` parses flags with `config.NewFlagSet`, resolves config with `config.Load`, validates it, opens bbolt, calls `crypto.LoadOrCreate`, optionally builds the Argo refresh coordinator, and passes everything to `api.New`.
- With `--key-source=anchorage`, `ans-backend` also builds `anchorageAdminClient` (`cmd/ans-backend/anchorage_admin.go`) using the same Anchorage URL/token/CA to proxy `/v1/anchorage/status` and `/v1/anchorage/backups` for the admin API/UI; envelope backup listing failures map `backup_disabled` to `api.ErrAnchorageBackupDisabled`.
- `ans-backend anchorage` is a separate mode: it serves the keyset custody API (`moored`/`underway`, cast off, moor, keyset, lifeboat, peer tow) and never opens the value store. `ans anchorage ...` is the matching operator CLI; point `--backend` at the Anchorage service. `--kube-secret` switches the envelope to a Kubernetes Secret.
- `ans-backend --key-source=anchorage` fetches the keyset from Anchorage at startup, retries while moored and writes it to the 0600 `--key-file`; in Kubernetes that path is a memory-backed volume.
- `ans anchorage keyset --out` and `replace --in` implement the offline rotation path.
- `ans-backend anchorage restore-envelope --from file --data-dir dir` restores an S3 envelope copy into a file store; Kubernetes users recreate the envelope Secret instead.
- The Anchorage process runs a tow loop while moored and a reload loop every 5 seconds while underway, so peer rotations converge without a restart.
- In Raft mode the backend also passes a `ClusterHealth` adapter: local `raft.Stats()`, the configured peer ID→API URL map and `VerifyLeader`. Compose already sets `--raft-probe-urls`; Helm derives them from the headless Service.
- The HTTP server sets read/write/idle/header limits; `/readyz` requires a known
  Raft leader.
- `ANS_BASE_PATH`/`basePath` moves the UI and `/v1` under a runtime prefix while
  health/metrics stay at the root; `ui.NewWithBase` receives the same prefix.
- `ANS_AUTH_PASSWORD_ENABLED`, `_SESSION_TTL`, `_LOCKOUT_THRESHOLD` and
  `_LOCKOUT_WINDOW` configure local password login. CLI and plugin auth remain
  token-only; user administration is the HTTP/UI surface.
- A missing or unreadable key stops startup; `--init-key` is the only path that
  creates a key. `readyz` still reports `key_missing`/`key_mismatch` when the
  process is running with a bad key.
- Shutdown listens for SIGINT/SIGTERM and calls `http.Server.Shutdown` with a 10s timeout, then cancels and waits for a running backup/key-escrow worker (30s bound).
- `ans-backend restore` applies `--max-bytes` (default 1 GiB) to the decompressed snapshot before import; snapshot writes stream from a bbolt read transaction.
- `ans` builds a `client.Client` from `--backend`, `--token` or `--token-file`, then executes one cobra command.
- `set`, `get` and `delete` take one reference `project/env/secret#field`; `project create|delete`, `env create|delete`, `secret create|delete`, `projects`, `secrets project/env` and `fields project/env/secret` manage structure. `set` reads `--value` or stdin; `get` writes the raw value to stdout without a newline.
- `token create --can-register-apps` grants the identity the refresh/usage-registration capability; `--admin` implies it.
- `ans check [refs...]` validates references via `POST /v1/check` (or reads YAML from stdin and collects refs with `resolve.Collect`); `ok` on success; 400/invalid refs map to usage exit 2 while 401/403/404 keep existing exit mapping. `ans usage register` registers/updates/clears a usage with kind/name/namespace/project/repo/path/revision/owner flags, ref args and `--clear`.
- `ans generate` resolves values before Helm and rendered output after it; under Argo it also collects `project/env/secret#field` refs and registers the application/source with the backend. Registration is best-effort and never fails a render.

## Key files

- `cmd/ans-backend/main.go` — process wiring, logging, graceful shutdown.
- `cmd/ans/main.go` — root command, flags, exit-code mapping.
- `cmd/ans/set.go`, `cmd/ans/get.go`, `cmd/ans/delete.go` — composite-reference value commands.
- `cmd/ans/projects.go` — project/environment/secret/projects/secrets/fields commands.
- `cmd/ans/token.go` — identity and project/environment/secret scope commands.
- `cmd/ans/check.go`, `cmd/ans/usage.go` — value-free reference check and generic usage registration.
- `cmd/ans/generate.go` — CMP render, values pre-resolution and reference registration.
- `cmd/ans-backend/main.go` — refresh coordinator/Argo HTTP wiring and API options.

## Public contracts

- Exit codes: `0` ok, `1` error, `2` usage, `4` not found, `5` unauthenticated.
- Environment: `ANS_BACKEND`, `ANS_TOKEN`, `ANS_TOKEN_FILE` for the CLI; `ANS_*` configuration for the backend.
- `ans get` output is byte-exact and has no trailing newline, so it is safe to pipe. The old two-argument `set project field` and `ans:project#field` forms are rejected.

## Dependencies

`internal/api`, `internal/client`, `internal/config`, `internal/crypto`, `internal/audit`, `internal/store/bbolt`, `spf13/cobra`.

## Consumed by

Operators, `deploy/compose/docker-compose.yml`, and future Kubernetes manifests.

## Gotchas

- New CLI commands must be registered in `cmd/ans/main.go`; cobra will not discover them otherwise.
- The CLI has no retry logic: a network failure is a non-zero exit, not a silent success.
- Logs go to stderr; audit events go to stdout. Do not merge them in the backend.

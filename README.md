# Anchor Safe

Minimal, self-hosted secret store for Kubernetes and GitOps. It keeps secret values encrypted at rest, owns the only decryption boundary, and is built to resolve `ans:<name>#<field>` placeholders at render time for Argo CD.

> Status: early. This tree implements the encrypted local core (`secret-core`): projects, fields, encryption at rest, CLI, HTTP API and audit. Raft replication, Helm packaging, the Argo CD plugin and the web UI are planned features.

## What works today

- Projects hold named fields; each project is stored as one encrypted document.
- A Tink AES-256-GCM keyset is generated on first start and reused afterwards.
- The Helm chart runs a three-node Raft cluster: one leader, automatic failover, shared key, ciphertext-only log. Compose stays single-node.
- `ans set`, `ans get`, `ans delete`, `ans projects` and `ans fields` over HTTP; raw bytes on stdout for scripting.
- `POST /v1/resolve` returns many values in one all-or-nothing call for future renderers.
- Every value operation requires a bearer token that maps to an identity with per-project roles.
- One JSON audit event per operation on stdout; values never appear in logs or audit.
- The data file contains ciphertext only.

## Quickstart with Docker

```bash
mkdir -p data devkeys   # host directories must exist and be owned by you
ANS_UID=$(id -u) ANS_GID=$(id -g) \
  docker compose -f deploy/compose/docker-compose.yml up -d --build

go build -o bin/ans ./cmd/ans

ANS_TOKEN=dev-token-0123456789 ./bin/ans --token dev-token-0123456789 \
  set payments db-password --value 's3cr3t-value'

./bin/ans --token dev-token-0123456789 get payments db-password; echo
```

The first start creates `devkeys/master.key` (mode `0600`) and `data/store.db`. Compose builds the backend from `deploy/backend/Dockerfile` or uses `ANS_BACKEND_IMAGE` when it is already present locally.

## Quickstart without Docker

```bash
go build -o bin/ans-backend ./cmd/ans-backend
go build -o bin/ans ./cmd/ans

./bin/ans-backend \
  --listen 127.0.0.1:8080 \
  --data-dir ./data \
  --key-file ./devkeys/master.key \
  --token dev-token-0123456789

# in another terminal
./bin/ans --token dev-token-0123456789 set payments db-password --value 's3cr3t-value'
./bin/ans --token dev-token-0123456789 get payments db-password
```

## Prove nothing leaked

```bash
grep -r 's3cr3t-value' data/ devkeys/ || echo "no plaintext in the store"
docker compose -f deploy/compose/docker-compose.yml logs backend | grep 's3cr3t-value' \
  || echo "no plaintext in the logs"
```

`make test-race` runs the same check as an automated test in `test/leak`.

## Configuration

Configuration precedence: flags > environment > file > defaults. Environment variables use the `ANS_` prefix.

| Flag | Environment | Default | Meaning |
|---|---|---|---|
| `--listen` | `ANS_LISTEN` | `127.0.0.1:8080` | API listen address |
| `--data-dir` | `ANS_DATA_DIR` | required | directory holding `store.db` |
| `--key-file` | `ANS_KEY_FILE` | required | Tink keyset path |
| `--token` | `ANS_TOKEN` | required | bearer token for API clients |
| `--token-file` | `ANS_TOKEN_FILE` | - | file containing the token |
| `--log-level` | `ANS_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `--config` | - | - | YAML configuration file |

CLI: `--backend` (`ANS_BACKEND`, default `http://127.0.0.1:8080`), `--token` (`ANS_TOKEN`), `--token-file` (`ANS_TOKEN_FILE`).

## Access control

The root token from configuration is the break-glass admin. Issue one scoped token per person or service:

```bash
ans --token "$ROOT" token create --name alice --project payments:editor
ans --token "$ROOT" token list
ans --token "$ROOT" token revoke <id>
```

`viewer` can list, reveal and resolve bound projects; `editor` can also write and delete; admins manage identities. A project without a binding is invisible. See [docs/auth.md](docs/auth.md).

## Web UI

The backend also serves a browser interface at `/`. Sign in by pasting a scoped token; the UI lists only the projects that token can access, reveals fields on demand, and lets editors add, replace and delete values. Admins get an Access screen to issue and revoke identities, with each new token shown once.

```bash
make build-embedded  # build ui/dist and embed it (-tags ui)
make ui-dev          # Vite dev server on :5173, proxying /v1 to :8080
make ui-check        # rebuild ui/dist and run the UI tests
```

`ui/dist` is generated and ignored by git. The embedded interface requires the `ui` build tag, which `make build-embedded` and the Docker image set; a plain `go build` produces an API-only binary. There is no CDN or external origin. The token is kept in `sessionStorage` for the tab session only, and secret values are never written to browser storage. See [docs/ui.md](docs/ui.md) for the security model, development workflow and the manual browser checklist.

## Security notes

- **Losing the key loses the data.** Back up `devkeys/master.key` separately from `data/store.db`; either alone is useless, both together are the secret store.
- The keyset file must not be readable by group or others. The backend refuses to start with a looser mode.
- This build uses one shared token and has no per-project authorization. Run it for one team, or wait for the `AccessPolicy` feature.
- The backend never writes plaintext Kubernetes Secrets; values exist in memory only.

## Backup and restore

Two artifacts must both survive: `data/store.db` (ciphertext) and `devkeys/master.key` (key). Back them up separately — together they are the secret store.

```bash
docker compose -f deploy/compose/docker-compose.yml stop backend
tar -czf "ans-data-$(date +%F).tgz" data/
tar -czf "ans-key-$(date +%F).tgz" devkeys/master.key
docker compose -f deploy/compose/docker-compose.yml start backend
```

Restore is the same in reverse. The automated drill is `go test -race ./test/restore`. The full procedure, incident playbook and pre-deployment checklist live in [docs/runbook.md](docs/runbook.md).

## Argo CD integration

The same `ans` binary resolves references in a pipeline and inside Argo CD:

```bash
helm template app ./chart | ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN"
```

`ans generate` detects Helm, Kustomize or plain YAML sources and resolves them in one pass — no Argo required. The plugin runs as an `argocd-repo-server` sidecar; install the chart with `argocd.enabled=true` and patch the repo-server as described in [docs/argo.md](docs/argo.md).

The plugin activates only for repositories containing `ans.yaml`, and it fails the sync when any reference cannot be resolved.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | success |
| `1` | other error |
| `2` | usage error |
| `4` | project or field not found |
| `5` | unauthenticated |

## Troubleshooting

- `store ... is locked by another process` — another backend already owns the data directory. Run one instance per data directory.
- `/readyz` returns `key_missing` — the key file could not be loaded; check permissions and the path.
- `/readyz` returns `key_mismatch` — the loaded key cannot decrypt existing data. Restore the matching key from backup.
- `401` on every call — `--token` does not match `ANS_TOKEN` on the backend.

## Development

```bash
make build
make verify   # go vet + go test -race ./...
make dev      # docker compose up
```

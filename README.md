# Anchor Safe

Minimal, self-hosted secret store for Kubernetes and GitOps. It keeps secret values encrypted at rest, owns the only decryption boundary, and resolves `<ans:<project>/<env>/<secret>#<field>>` placeholders at render time for Argo CD.

> Status: early. The tree includes the encrypted store, Raft replication, scoped identities, the CLI, the Argo CD plugin, Helm packaging and the embedded web UI. Schema 4 stores a project index with environments and one encrypted record per secret; schema 1–3 data is a hard break with no migration path.

> New here? Follow [docs/quickstart.md](docs/quickstart.md) for a guided install on k3s/Kubernetes with the UI, roles and Anchorage.

## What works today

- Projects hold environments; each environment holds named secrets, and each secret holds named fields. Schema 4 stores an encrypted project index plus one encrypted record per secret.
- A Tink AES-256-GCM keyset is generated on first start and reused afterwards.
- The Helm chart runs a three-node Raft cluster: one leader, automatic failover, shared key, ciphertext-only log. Compose stays single-node.
- `ans project create`, `ans env create`, `ans secret create`, `ans set`, `ans get`, `ans delete`, `ans projects`, `ans secrets` and `ans fields` over HTTP.
- `POST /v1/resolve` returns many values in one all-or-nothing call; references are `project/env/secret#field`.
- Every value operation requires a bearer token with a viewer/editor role on a project, a `project/env`, or a `project/env/secret`.
- One JSON audit event per operation on stdout; values never appear in logs or audit.
- The embedded React UI edits a secret as a whole: masked by default, one Reveal, Fields/JSON, atomic save.
- The UI can sign in with a pasted token or a local username/password; admins create users in **Access → Users**. Password login issues an ordinary short-lived token, so the CLI and plugin stay token-based.
- Secret changes can hard-refresh only the Argo CD applications registered for the changed field (opt-in, audited).
- The data file contains ciphertext only.

## Quickstart with Docker

```bash
mkdir -p data devkeys   # host directories must exist and be owned by you
ANS_UID=$(id -u) ANS_GID=$(id -g) \
  docker compose -f deploy/compose/docker-compose.yml up -d --build

go build -o bin/ans ./cmd/ans

export ANS_TOKEN=dev-token-0123456789
./bin/ans project create payments
./bin/ans env create payments dev
./bin/ans secret create payments/dev/database
./bin/ans set payments/dev/database#db-password --value 's3cr3t-value'
./bin/ans get payments/dev/database#db-password; echo
```

The first start creates `devkeys/master.key` (mode `0600`) and `data/store.db`; a one-shot `drop-anchor` Compose service makes a fresh checkout work without a manual key step. Compose builds the backend from `deploy/backend/Dockerfile` or uses `ANS_BACKEND_IMAGE` when it is already present locally.

If `data/` was created by a pre-0.6 build, run `make dev-reset`: it stops the stack, moves the old dev store to `data.bak.<timestamp>`, and starts again on an empty schema-4 store. `data/raft3` and `devkeys` are preserved.

This release does not migrate schema-1–3 data. If `data/` comes from an older build, back it up, stop the stack, remove `data/` and `devkeys/`, and recreate projects, environments and secrets. GitOps manifests must use `<ans:<project>/<env>/<secret>#<field>>`; the old `ans:<project>/<secret>#<field>` and `ans:<project>#<field>` forms fail the render.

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
export ANS_TOKEN=dev-token-0123456789
./bin/ans project create payments
./bin/ans env create payments dev
./bin/ans secret create payments/dev/database
./bin/ans set payments/dev/database#db-password --value 's3cr3t-value'
./bin/ans get payments/dev/database#db-password
```

## Prove nothing leaked

```bash
grep -r 's3cr3t-value' data/ devkeys/ || echo "no plaintext in the store"
docker compose -f deploy/compose/docker-compose.yml logs backend | grep 's3cr3t-value' \
  || echo "no plaintext in the logs"
```

`make test-race` runs the same check as an automated test in `test/leak`.

## Release images and chart

GitHub Actions publishes tagged releases to GitHub Container Registry:

| Artifact | Reference |
|---|---|
| Backend | `ghcr.io/anchor-safe/ans-backend:<version>` |
| Argo plugin | `ghcr.io/anchor-safe/ans-plugin:<version>` |
| Helm chart | `oci://ghcr.io/anchor-safe/charts/anchor-safe:<version>` |

The chart defaults point at `ghcr.io/anchor-safe`. Install a release into the
Argo CD namespace when the plugin is enabled:

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.9.0 \
  -n argocd \
  --set argocd.enabled=true
```

The images and the chart are public on GHCR, so no registry login is required.
CI and release details, including version checks, package visibility and local
equivalents, are in [docs/release.md](docs/release.md).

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

The root token from configuration is the break-glass admin; the chart stores it
in `ans-anchor-safe-token`. There is no username/password login: paste a token
into the UI or pass it to the CLI. Read it with
`kubectl -n argocd get secret ans-anchor-safe-token -o jsonpath='{.data.token}' | base64 -d`
and create a personal admin or a scoped token. Issue one scoped token per person
or service:

```bash
ans --token "$ROOT" token create --name alice --project payments:editor
ans --token "$ROOT" token create --name bob --env payments/dev:viewer
ans --token "$ROOT" token create --name carol --secret payments/dev/database:viewer
ans --token "$ROOT" token list
ans --token "$ROOT" token revoke <id>
```

`viewer` can list, reveal and resolve a bound project, environment or secret; `editor` can also create, replace and delete secrets and fields; a project editor creates environments, and admins manage identities. A project without a binding is invisible; an environment binding exposes only that environment, and a secret binding only that secret. Project, environment and secret grants are additive: the strongest role wins. See [docs/auth.md](docs/auth.md).

## Key rotation

Use `ans-backend key rotate` to add a new primary key, update the shared key Secret and restart every backend node, then start `POST /v1/keys/reencrypt` and watch `GET /v1/keys/status`. Old keys stay for decryption and old backups remain restorable until every backup using them expires. See [docs/runbook.md](docs/runbook.md#key-rotation).

## Web UI

The backend also serves a browser interface under the configured base path (`/` by default, `/ans/` with `basePath: /ans`). Sign in by pasting a token; there is no username or password. The UI lists only the projects, environments and secrets that token can access, reveals a whole secret on demand, and lets editors switch between field rows and a JSON object before saving atomically. The sidebar shows the project → environment tree, projects open on an environment overview, each environment opens its own secret workspace, project and secret lists are searchable and paginated, and in-app changes refresh them without a reload. Admins get an Access screen for bindings, Backups/Audit screens and a read-only Crow's Nest operations view for cluster, keys and readiness state. See [docs/ui.md#signing-in](docs/ui.md#signing-in) for the port-forward and token steps.

```bash
make build-embedded  # build ui/dist and embed it (-tags ui)
make ui-dev          # Vite dev server on :5173, proxying /v1 to :8080
make ui-check        # rebuild ui/dist and run the UI tests
```

`ui/dist` is generated and ignored by git. The embedded interface requires the `ui` build tag, which `make build-embedded` and the Docker image set; a plain `go build` produces an API-only binary. There is no CDN or external origin. The token is kept in `sessionStorage` for the tab session only, and secret values are never written to browser storage. See [docs/ui.md](docs/ui.md) for the security model, development workflow and the manual browser checklist.

## Upgrading from the field model

Schema 1 (`project → fields`), schema 2 (one project document) and schema 3 (two-level project/secret) are not readable by this build and there is no migration command. Back up `data/` and `devkeys/`, stop the old stack, start with a fresh data directory, and recreate projects, environments and secrets. Update every manifest from `ans:<project>#<field>` or `ans:<project>/<secret>#<field>` to `<ans:<project>/<env>/<secret>#<field>>`; the resolver rejects the old forms.

## Security notes

- **Losing the key loses the data.** Back up `devkeys/master.key` separately from `data/store.db`; either alone is useless, both together are the secret store.
- The keyset file must not be readable by group or others. The backend refuses to start with a looser mode.
- Scoped identities use viewer/editor roles on a project, a `project/env`, or a `project/env/secret`; the root token remains the break-glass admin.
- The backend never writes plaintext Kubernetes Secrets; values exist in memory only.

## Backup and restore

Two artifacts must both survive: `data/store.db` (ciphertext) and `devkeys/master.key` (key). Back them up separately — together they are the secret store.

```bash
docker compose -f deploy/compose/docker-compose.yml stop backend
tar -czf "ans-data-$(date +%F).tgz" data/
tar -czf "ans-key-$(date +%F).tgz" devkeys/master.key
docker compose -f deploy/compose/docker-compose.yml start backend
```

Restore is the same in reverse. The automated drill is `go test -race ./test/restore`. Backup retention is opt-in: set `backup.retention.maxSnapshots` / `maxAge` / `minSnapshots` in Helm values (or `ANS_BACKUP_RETENTION_*`), and grant `DeleteObject` on the backup prefix. The full procedure, incident playbook and pre-deployment checklist live in [docs/runbook.md](docs/runbook.md).

## Argo CD integration

The same `ans` binary resolves references in a pipeline and inside Argo CD:

```bash
helm template app ./chart | ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN"
```

`ans generate` detects Helm, Kustomize or plain YAML sources and resolves them in one pass — no Argo required. The plugin runs as an `argocd-repo-server` sidecar; install the chart with `argocd.enabled=true` and patch the repo-server as described in [docs/argo.md](docs/argo.md).

Select the plugin with `plugin.name: ans` in the Application source; it fails the sync when any reference cannot be resolved.

## CI and Ansible examples

- [examples/gitlab-ci](examples/gitlab-ci/README.md) — single GitLab CI job that keeps `ANS_TOKEN` in masked/protected CI/CD Variables, renders a manifest with `ans resolve`, and applies it without artifacts.
- [examples/ansible](examples/ansible/README.md) — Ansible playbook/template using the [ans lookup plugin](contrib/ansible/plugins/lookup/ans.py) (`lookup('ans', 'project/env/secret#field')`) with `no_log: true`.

Both examples use the existing batch `/v1/resolve` API and scoped viewer tokens. Validate references in CI without revealing values:

```bash
ans check < deploy/manifest.yaml.tpl
```

Automation can also record where and by whom a secret is used (Ansible, GitLab CI, scripts, Argo CD) with a token that has `--can-register-apps` and view access to the referenced secrets:

```bash
ans usage register --kind gitlab --name infra/db-config \
  --repo infra/db-config --path .gitlab-ci.yml --revision "$CI_COMMIT_SHA" \
  --owner platform payments/prod/database#password
```

The record appears in **Used by** on the secret; `--clear` with the same identity fields removes it.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | success |
| `1` | other error |
| `2` | usage error |
| `4` | project, environment, secret or field not found |
| `5` | unauthenticated |

## Troubleshooting

- `store ... is locked by another process` — another backend already owns the data directory. Run one instance per data directory.
- `/readyz` returns `key_missing` — the key file could not be loaded; check permissions and the path.
- `/readyz` returns `key_mismatch` — the loaded key cannot decrypt existing data. Restore the matching key from backup.
- `401` on every call — `--token` does not match `ANS_TOKEN` on the backend.

## Production

[docs/production.md](docs/production.md) is the go-live profile: topology, TLS
and network policy, backup/escrow objectives, restore drill, alerts and the
upgrade order. The example values are in
[deploy/helm/values-production.example.yaml](deploy/helm/values-production.example.yaml);
prometheus alert rules are in
[deploy/observability/ans-alerts.yaml](deploy/observability/ans-alerts.yaml).

Before exposing an installation, read [SECURITY.md](SECURITY.md) and rotate the
generated root token. Anchor Safe is pre-1.0 and schema 4 has no migration path.

## Development

```bash
make build
make verify   # go vet + go test -race ./...
make dev      # docker compose up
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full gate list and review rules.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

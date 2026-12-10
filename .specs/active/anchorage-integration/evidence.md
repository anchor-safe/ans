# Anchorage integration — evidence

Date: 2026-12-10
Branch: `feature/anchorage-integration`

## Gates

| Gate | Result |
|---|---|
| `go test ./internal/... ./cmd/... -count=1` | pass |
| `make verify` (`go vet` + `go test -race`) | pass |
| `make ui-check` | pass, 110 tests |
| `make helm-lint` (lint + `anchorage-render.sh`) | pass |
| `bash test/helm/plugin-token-bootstrap.sh` | pass |
| `docker build -f deploy/backend/Dockerfile` | pass |
| live rotation flow (`rotation.log`) | pass |
| live key-source flow (`keysource.log`) | pass |
| kind e2e (`kind-e2e.log`) | pass |

## AC evidence

### AC-001 Kubernetes Secret store

- `internal/anchorage/kube_test.go` — `TestKubeStoreCreateThenUpdate` covers create, update with `resourceVersion`, load and `Path`; `TestKubeStoreEmptySecretIsEmpty` covers a Secret without the `keyset` key.
- `internal/anchorage/kube.go` uses the service account token, creates the Secret on first save and retries update conflicts.

### AC-002 Key source

- `cmd/ans-backend/keysource_test.go` — fetch, 0600 write, retry on `409`, bad token, invalid keyset rejected before writing, token file.
- `keysource.log` — a real backend started with `--key-source=anchorage` against a live Anchorage, reported `ready`, fetched version 2, and `/v1/keys/status` showed both key IDs; the key file was `0600`.

### AC-003 One-step bootstrap

- `internal/anchorage/service_test.go` — `TestCastOffInitCreatesKeyset`.
- `internal/anchorage/server_test.go` — `TestCastOffInitEndpoint`.
- `cmd/ans/anchorage_test.go` — `TestAnchorageCallSendsInit`.
- `rotation.log` — `cast-off --init` on an empty store went `underway` with version 1.

### AC-004 Helm modes

- `test/helm/anchorage-render.sh` asserts default mode keeps `key-src`/`copy-key` and has no Anchorage key source; Anchorage mode has Deployment/Service/token Secret/Role/RoleBinding/PDB/NetworkPolicy, `--key-source=anchorage`, the URL, the token mount and `medium: Memory`, and no `key-src`, `copy-key` or drop-anchor resources.
- The same script renders `anchorage.enabled=true` with `restore.enabled=true` and asserts the `fetch-key` init container downloads the keyset before `restore-data`.
- `make helm-lint` passes; `helm template` with `anchorage`, `argocd`, `networkPolicy` and `pdb` enabled renders.

### AC-005 Rotation path

- `cmd/ans/anchorage.go` — `keyset --out` and `replace --in`.
- `rotation.log` — export, `ans-backend key rotate`, replace; version 1 → 2 and key IDs `[2136019756 1897807317]`.
- `docs/anchorage.md` documents the restart after replace.

### AC-006 Kind end-to-end

- `test/e2e-kind/anchorage/run.sh` creates kind, installs local-path, builds and loads the image, installs the chart with `anchorage.enabled=true`, casts off one replica, waits for peer tow, reads a value, rotates the keyset, checks the backend primary key after restart, restarts an Anchorage replica and a backend pod, and reads again.
- `kind-e2e.log` — exit 0; the final run reported `anchorage kind e2e passed`.
- `.github/workflows/kind-e2e.yml` runs the same script on path changes.

## Fixes found during integration

- `ans-backend anchorage` dispatch was missing after the core split; restored in `cmd/ans-backend/main.go` and the image now carries `ans` for one-command bootstrap.
- `--key-source` flags were bound without being declared; added to `config.NewFlagSet`.
- The token Secret is mounted with an `items` path so `/run/secrets/anchorage-token` matches the flag.
- `restore.enabled` was initially rejected with Anchorage; a `fetch-key` init container now downloads the keyset before `restore-data`.
- Kind e2e found and fixed: an Anchorage memory limit of 128Mi caused OOMKilled during Argon2id (now 512Mi); the default service-account token could not mount under a read-only rootfs (now a projected token/CA under `/run/secrets` with automount off); the script assumed a `local-path` StorageClass while the provisioner creates `standard`; and rotation written by one replica left the other stale (now a 5s reload loop).

## Limits

- No TLS/TokenReview between ans and Anchorage; a token Secret is the gate.
- Full cold start is manual; there is no auto-unseal. With `restore.enabled`, Anchorage must be cast off before the `fetch-key` init container can run.
- Automatic rotation is not implemented; the offline export/rotate/replace path is documented.
- The envelope Secret is left behind on `helm uninstall` by design.
- Kind validates a generic Kubernetes install; a final k3s rollout is still recommended for node-level storage and networking differences.

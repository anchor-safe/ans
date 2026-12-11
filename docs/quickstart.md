# Quickstart on Kubernetes

A guided first run on a real k3s or Kubernetes cluster: install the chart,
cast off Anchorage, create a secret in the UI, read it with the CLI, check
roles, audit and Crow's Nest. About 15–20 minutes.

Kind is only used by CI; this guide assumes your cluster.

## Prerequisites

- Kubernetes 1.28+ with `kubectl` and Helm 3.14+.
- A default StorageClass for the three Raft PVCs. k3s ships `local-path`:
  ```bash
  kubectl get storageclass
  ```
- A token for the UI/CLI. This guide sets one explicitly:
  ```bash
  TOKEN=$(openssl rand -hex 16)
  ```
- Optional but recommended: a registry the cluster can pull from. If you use
  the source checkout on a single-node k3s, you can import the image locally.

## 1. Install

### From a checkout (works before a release tag exists)

```bash
docker build -t ans-backend:dev -f deploy/backend/Dockerfile .

# single-node k3s: make the image visible to containerd
docker save ans-backend:dev | sudo k3s ctr images import -

helm upgrade --install ans deploy/helm -n ans --create-namespace \
  --set image.repository=ans-backend \
  --set image.tag=dev \
  --set image.pullPolicy=IfNotPresent \
  --set token="$TOKEN" \
  --set anchorage.enabled=true
```

For a multi-node k3s, import the image on every server/agent that can run the
pods, or push it to a registry and set `image.repository`/`image.tag` to that
reference.

### From GHCR (after the release is published)

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.7.0 -n ans --create-namespace \
  --set token="$TOKEN" \
  --set anchorage.enabled=true
```

`anchorage.enabled=true` removes the keyset Secret from the chart: the backend
fetches the keyset from Anchorage, and `/keys` is a memory-backed volume.

## 2. Cast off

The Anchorage pods start `moored`; they are `Running` but `0/1` ready. That is
intentional. Create the keyset and load it:

```bash
POD=$(kubectl -n ans get pod -l app.kubernetes.io/component=anchorage \
  -o jsonpath='{.items[0].metadata.name}')

read -rsp "Anchorage passphrase: " PASSPHRASE; echo
# at least 12 characters; it is never stored by the chart
printf '%s\n' "$PASSPHRASE" | kubectl -n ans exec -i "$POD" -- \
  ans --backend http://127.0.0.1:8090 \
  --token-file /run/secrets/anchorage-token \
  anchorage cast-off --init
```

Expected:

```text
state: underway
initialized: true
version: 1
primary key: ...
```

The second replica takes a tow automatically. Wait for both and for the
backend:

```bash
kubectl -n ans rollout status statefulset/ans-anchor-safe-anchorage
kubectl -n ans rollout status statefulset/ans-anchor-safe
```

Expected: `2/2` and `3/3`. The passphrase is never stored by the chart; keep it
somewhere safe. There is no auto-unseal.

## 3. Open the UI

```bash
kubectl -n ans port-forward svc/ans-anchor-safe 8080:80
```

Open <http://127.0.0.1:8080> and paste `$TOKEN`.

1. Create project `demo`.
2. Create environment `dev`.
3. Create secret `app` and add a field `password` with any value.
4. Reveal it once, then save.

## 4. Use the CLI

```bash
go build -o bin/ans ./cmd/ans
export ANS_BACKEND=http://127.0.0.1:8080
export ANS_TOKEN=$TOKEN

./bin/ans projects
./bin/ans secrets demo/dev
./bin/ans get demo/dev/app#password; echo
```

CLI and UI use the same encrypted store and audit log.

## 5. Try a scoped role

```bash
VIEWER_TOKEN=$(./bin/ans token create --name viewer --project demo:viewer \
  | sed -n 's/^token: //p')

ANS_TOKEN=$VIEWER_TOKEN ./bin/ans get demo/dev/app#password
# expected: 403 forbidden
```

In the UI, log out and sign in with the viewer token. The sidebar shows `demo`,
but `/audit` and `/operations` redirect to `/projects`.

## 6. Audit and Crow's Nest

Sign back in as admin.

- `/audit` — filter by operation `reveal`; open the event detail. Values never
  appear in audit.
- `/operations` (Crow's Nest) — leader, voters, term, applied index, per-node
  health (3/3), keyset IDs, readiness, backup and escrow summaries. The page is
  read-only.

## 7. Optional: rotate a key

This is the offline rotation path. It needs `ans-backend` on the host.

```bash
go build -o bin/ans-backend ./cmd/ans-backend
ATOKEN=$(kubectl -n ans get secret ans-anchor-safe-anchorage-token \
  -o jsonpath='{.data.token}' | base64 -d)

kubectl -n ans port-forward svc/ans-anchor-safe-anchorage 8090:8090
# in another terminal:
./bin/ans --backend http://127.0.0.1:8090 --token "$ATOKEN" \
  anchorage keyset --out keyset.bin
./bin/ans-backend key rotate --key-file keyset.bin
./bin/ans --backend http://127.0.0.1:8090 --token "$ATOKEN" \
  anchorage replace --in keyset.bin

kubectl -n ans rollout restart statefulset/ans-anchor-safe
kubectl -n ans rollout status statefulset/ans-anchor-safe
./bin/ans get demo/dev/app#password; echo
```

The old key stays for decryption; new writes use the new primary. See
[anchorage.md](anchorage.md) for the full model.

## 8. Clean up

```bash
helm -n ans uninstall ans
kubectl delete namespace ans
```

`helm uninstall` leaves the Anchorage envelope Secret on purpose. Deleting the
namespace removes it and the data; without the passphrase or a lifeboat the
keyset is gone.

## Argo CD plugin

This guide installs into `ans` with `argocd.enabled=false`, so no Argo CD
resources are created. The value API and UI work in any namespace, but the CMP
sidecar is namespace-bound:

- the repo-server patch is applied to `argocd-repo-server` in the release
  namespace;
- the sidecar's `ANS_TOKEN` is a `secretKeyRef`, and a Secret reference cannot
  cross namespaces.

For a cross-namespace setup, keep this release in `ans` and point the chart at
the Argo CD namespace:

```bash
helm upgrade --install ans ... -n ans --create-namespace \
  --set argocd.enabled=true \
  --set argocd.namespace=argocd \
  --set argocd.pluginToken.bootstrap=true

kubectl -n ans get configmap ans-anchor-safe-repo-server-patch \
  -o jsonpath='{.data.patch\.yaml}' \
  | kubectl -n argocd patch deployment argocd-repo-server --patch-file /dev/stdin
```

The chart creates the scoped plugin token Secret in `argocd`; the root token
stays in `ans`. Helm needs permission to create the Role/RoleBinding there. If
the token is managed elsewhere, use
`--set argocd.pluginToken.existingSecret=<name>` instead of bootstrap.

With `anchorage.enabled=true`, do this in two phases: install with
`--set argocd.enabled=false`, cast off Anchorage, then upgrade with
`argocd.enabled=true`. The plugin-token bootstrap hook waits for the backend,
and the backend waits for Anchorage. See [argo.md](argo.md).

## Without Anchorage

If you only want the simplest install, omit `anchorage.enabled=true`. The chart
uses the `drop-anchor` Job and a keyset Secret; there is no cast off. Everything
else in this guide works the same.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Anchorage pods `0/1` | service is `moored` | run the `cast-off` command |
| Backend pods wait, `/readyz` = `anchorage_moored` | Anchorage not cast off | cast off; the backend retries |
| PVCs `Pending` | no default StorageClass | install one or set `persistence.storageClass` |
| `ImagePullBackOff` with a local image | image missing on that node | `k3s ctr images import` on each node or push to a registry |
| UI is blank from a local binary | built without the `ui` tag | use the container image or `make build-embedded` |
| `403` for the viewer | binding is project-only | expected; check `ans token list` |
| Port-forward drops | process ended | rerun `kubectl port-forward` |

## What you proved

- Values are encrypted at rest and never appear in audit or logs.
- UI and CLI share one store and one authorization model.
- Scoped tokens are deny-by-default.
- Anchorage serves the keyset only after an operator casts off; a second replica
  takes a tow.
- Crow's Nest reports cluster, key, readiness and per-node health.

Next: [Anchorage](anchorage.md), [runbook](runbook.md),
[Argo CD plugin](argo.md).

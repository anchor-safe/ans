# Argo CD Integration

The `ans` plugin resolves Anchor Safe references at render time. It is a thin client of the backend: it holds no key and never logs values. In Helm mode it resolves values before Helm and the rendered stream after it; one values file is passed through stdin, several through short-lived `0600` files.

The same binary works outside Argo:

```bash
helm template app ./chart | ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN"
ans generate --path ./manifests   # detects Helm, Kustomize or plain YAML
```

## Install

1. Release images and the chart are published to GHCR by the release workflow:
   `ghcr.io/anchor-safe/ans-backend:<version>`, `ghcr.io/anchor-safe/ans-plugin:<version>`,
   and `oci://ghcr.io/anchor-safe/charts/anchor-safe:<version>`. The chart
   defaults to those images. For a local build:

```bash
docker build -f deploy/backend/Dockerfile -t ghcr.io/anchor-safe/ans-backend:0.8.0 .
docker build -f deploy/plugin/Dockerfile  -t ghcr.io/anchor-safe/ans-plugin:0.8.0  .
```

2. Install the chart. The simplest layout puts it in the Argo CD namespace:

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.8.0 \
  -n argocd \
  --set argocd.enabled=true
```

### Cross-namespace install

Keep the backend in its own namespace and the plugin in Argo CD:

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.8.0 \
  -n ans --create-namespace \
  --set argocd.enabled=true \
  --set argocd.namespace=argocd \
  --set argocd.pluginToken.bootstrap=true
```

The chart creates the scoped `<fullname>-plugin-token` Secret in `argocd` and a
Role/RoleBinding for the bootstrap ServiceAccount there. Helm needs permission
to create those objects in the Argo CD namespace. The root token stays in the
release namespace.

If `anchorage.enabled=true`, install in two phases: first with
`--set argocd.enabled=false`, cast off Anchorage, then upgrade with
`--set argocd.enabled=true`. The plugin-token bootstrap hook waits for the
backend, and the backend waits for Anchorage; a single install would block
until Helm times out.

If the token is managed outside Helm, pass
`--set argocd.pluginToken.existingSecret=<name>` instead of `bootstrap=true`.
The Secret must exist in `argocd` and contain a scoped ans token under `token`.
A cross-namespace install without `bootstrap` or `existingSecret` fails to
render rather than producing a patch that cannot resolve its Secret.

Use `--set image.repository=...` and `--set argocd.pluginImage.repository=...`
for a mirror. The GHCR images and chart are public, so no login is required;
a private mirror needs `helm registry login` and image pull secrets. See
[docs/release.md](release.md) for the release process and package visibility.

The first start generates the key at `/keys/master.key` on its own PVC and a 32-character token in `ans-anchor-safe-token`. No unseal, no manual key generation.

3. Patch the repo-server (the chart cannot own a third-party Deployment). Read
   the ConfigMap from the release namespace and patch in the Argo CD namespace:

```bash
kubectl -n ans get configmap ans-anchor-safe-repo-server-patch \
  -o jsonpath='{.data.patch\.yaml}' \
  | kubectl -n argocd patch deployment argocd-repo-server --patch-file /dev/stdin
```

Re-apply this patch **after every Argo CD upgrade**; an upgrade recreates the Deployment and drops the sidecar. After an ans chart upgrade that changes the CMP config, restart the repo-server so the sidecar reloads it:

```bash
kubectl -n argocd rollout restart deploy/argocd-repo-server
kubectl -n argocd rollout status deploy/argocd-repo-server --timeout=180s
```

4. Set `plugin.name: ans` in the Application source. The plugin is never
   auto-selected: a source without the plugin name renders natively.

The plugin is selected per Application, so ApplicationSet templates, Helm charts
and app-of-apps that generate Application manifests only add the `plugin` block;
no file is added to the source repository.

Upgrading from 0.4.x: add `plugin.name: ans` to every Application that relied on
`ans.yaml` before installing 0.5.0. Without it, Argo CD renders the source
natively and placeholders stay literal.

## Verify the plugin

The sidecar is up when the repo-server pod has `ans-plugin` ready alongside
`repo-server` (plus any other CMP sidecars), and the plugin serves its socket:

```bash
kubectl -n argocd get pods -l app.kubernetes.io/name=argocd-repo-server \
  -o jsonpath='{range .items[*]}{.metadata.name}{" "}{range .status.containerStatuses[*]}{.name}{":"}{.ready}{" "}{end}{"\n"}{end}'

kubectl -n argocd logs deploy/argocd-repo-server -c ans-plugin --tail=20
# ... serving on /home/argocd/cmp-server/plugins/ans.sock
```

Check that the scoped token reaches the backend:

```bash
POD=$(kubectl -n argocd get pod -l app.kubernetes.io/name=argocd-repo-server \
  -o jsonpath='{.items[0].metadata.name}')
kubectl -n argocd exec "$POD" -c ans-plugin -- sh -c \
  'curl -sf -H "Authorization: Bearer $ANS_TOKEN" "$ANS_BACKEND/v1/me"'
```

A full render needs an Application with `plugin.name: ans` and a manifest that
references an existing project, environment and secret. For example:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: ans-smoke
data:
  value: <ans:demo/dev/main#value>
```

Create `demo/dev/main#value` with a root or editor token after creating the `dev` environment, then point an Application
at the same path:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: ans-smoke
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://git.example.com/apps.git
    targetRevision: HEAD
    path: smoke
    plugin:
      name: ans
  destination:
    server: https://kubernetes.default.svc
    namespace: default
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
```

After `Synced/Healthy`, `kubectl -n default get configmap ans-smoke -o
jsonpath='{.data.value}'` must return the secret value. Then reference a missing
secret and sync again: the sync must fail and name the reference, never render an
empty value.

## Source kinds

`ans generate` picks the renderer in this order:

| Condition | Renderer |
|---|---|
| `HELM_REPO_URL` and `HELM_CHART_NAME` are set | `helm template <chart> --repo <url>` (remote chart) |
| `Chart.yaml` in the source directory | `helm template` (values from `ARGOCD_ENV_HELM_VALUES_FILES`) |
| `kustomization.yaml`, `kustomization.yml` or `Kustomization` | `kustomize build` |
| otherwise | every top-level `*.yaml`/`*.yml` in sorted order; a leftover `ans.yaml` is skipped |

## Remote Helm charts

An application can keep its values in a private git repository while the chart
comes from a private Helm repository. The plugin fetches the chart itself; the
Application source remains the git path and sets `plugin.name: ans`.

```yaml
source:
  repoURL: https://git.example.com/values.git
  targetRevision: HEAD
  path: helm/blackbox-exporter
  plugin:
    name: ans
    env:
      - name: HELM_REPO_URL
        value: https://nexus.example.com/repository/helm/
      - name: HELM_CHART_NAME
        value: prometheus-blackbox-exporter
      - name: HELM_CHART_VERSION
        value: 9.4.0
      - name: HELM_VALUES_FILES
        value: values.yaml
      - name: HELM_CREDENTIALS_TYPE
        value: NEXUS
```

`HELM_CHART_VERSION` is optional; pin it in production. `HELM_RELEASE_NAME` is
optional and defaults to `ARGOCD_APP_NAME`. Remote mode accepts HTTP(S) Helm
repositories; OCI charts are not supported in this version.

Values are resolved **before** Helm, so chart transformations such as
`b64enc`, `sha256sum` and `quote` receive the real secret. A single values file
is sent through stdin; several files are written as ordered `0600` files and
removed after the render. The rendered stream is resolved again for references
that live in chart templates or manifests. `values.yaml` is used when
`HELM_VALUES_FILES` is empty. Inline `HELM_VALUES` and `HELM_SETTINGS` are not
supported in this version.

### Helm credentials

Credentials are never rendered from values. Mount the Helm repository Secret
into the plugin sidecar and configure the file names:

```yaml
argocd:
  helmHome: /tmp/ans-helm
  helmCredentials:
    secretName: pap-helm-we-on-credentials
    mountPath: /app/ans/secret
    usernameFile: NEXUS_HELM_USERNAME
    passwordFile: NEXUS_HELM_PASSWORD
    # optional: caFile, certFile, keyFile, defaultType,
    # insecureSkipTLSVerify, passCredentials
```

The plugin resolves credentials in this order: explicit `HELM_USERNAME_FILE` /
`HELM_PASSWORD_FILE`, then `HELM_CREDENTIALS_TYPE` with
`<TYPE>_HELM_USERNAME` / `<TYPE>_HELM_PASSWORD`, then `username` / `password`,
then a single auto-detected pair. Missing explicit files and ambiguous pairs
fail the render. The Secret is mounted read-only and its values are never
logged. The Helm cache/config/data directory is a writable emptyDir.

### Migrating from passwork

The passwork plugin's Helm parameters are compatible: keep
`HELM_REPO_URL`, `HELM_CHART_NAME`, `HELM_CHART_VERSION`, `HELM_VALUES_FILES`
and `HELM_CREDENTIALS_TYPE`, and change only `plugin.name` to `ans`. Reuse the
existing Helm credential Secret by pointing `argocd.helmCredentials` at it.
Replace `<pap:...>` placeholders with `<ans:...>`; `<pap:...>` is not treated
as an ans reference and would be deployed literally. After cutover, remove the
passwork sidecar and its vault credentials; the Helm repository Secret remains
infrastructure.

## Automatic refresh and sync on secret change

The plugin registers the applications and fields it rendered. When a secret
field is committed, the backend hard-refreshes only the applications registered
for that field (forcing a fresh render/cache refresh), syncs them and waits for
the sync operation to finish, then hard-refreshes once more so the comparison
and status reflect the applied Secret. No ApplicationSet label or manual
annotation is required; the Application keeps `plugin.name: ans`, which is also
the selection contract.

- Hard refresh runs first because Argo CD caches rendered manifests by Git
  revision, while ans values live in the backend; `refresh=hard` uses
  `NoCache=true` and refreshes the manifest cache. Sync then applies the fresh
  manifests with ordinary apply semantics: no `prune`, `force` or `replace`, so
  an existing Secret is updated in place rather than recreated. The backend
  polls the Application until the sync operation reaches
  `Succeeded`/`Failed`/`Error`, then refreshes again. `syncTimeout` (default
  `5m`) bounds the wait.
- Same-value writes do not sync/refresh; field/secret/environment/project deletion does.
- Refreshes are coalesced per application with a 10s debounce and bounded
  concurrency; a 404 removes the deleted application from the index.
- Refresh/sync are best-effort and audited as `argo_sync` / `argo_refresh`; a
  failed Argo call never rolls back the secret write. A 2xx refresh response
  still audits `error` when Argo reports a `ComparisonError` or `InvalidSpecError`.
  A failed pre-sync refresh skips sync.
- On backend restart and after a Raft leader change, the leader refreshes
  indexed applications in a staggered pass without syncing them (followers do
  neither); startup reconciliation must not trigger a mass sync.
- Sync failures are audited/logged. A `409` or `400 another operation is already
  in progress` waits for the running operation and retries sync once before the
  final refresh. Transient 5xx responses use the configured retry/backoff policy.
- One Argo CD instance is supported. `argocd.refresh.appNamespace` is the
  default Application namespace for registrations that omit one (`argocd`
  when unset).

Enable it in chart values and provide a scoped Argo CD token Secret:

```yaml
argocd:
  refresh:
    enabled: true
    url: https://argocd-server.argocd.svc
    appNamespace: argocd
    existingSecret: ans-argo-refresh-token
    tokenKey: token
    # optional:
    caSecret: ""
    insecureSkipTLSVerify: false
    debounce: 10s
    concurrency: 4
    timeout: 30s
    retries: 5
    sync: true        # default; false keeps refresh-only behavior
    syncTimeout: 5m   # maximum wait for one sync operation to finish
```

The Argo account needs `applications, get` (hard refresh) and
`applications, sync` (apply). It never needs admin. Example RBAC:

```csv
p, role:ans-refresh, applications, get, */*, allow
p, role:ans-refresh, applications, sync, */*, allow
g, ans-refresh, role:ans-refresh
```

### Create the refresh token

The chart does not create or manage Argo CD accounts. On an existing Argo CD
instance:

1. Enable an API-key account in `argocd-cm` (additive patch):

   ```bash
   kubectl -n argocd patch cm argocd-cm --type merge \
     -p '{"data":{"accounts.ans-refresh":"apiKey"}}'
   ```

2. Add the role and binding to `argocd-rbac-cm`. Edit the ConfigMap directly so
   the existing `policy.csv` is preserved, and append:

   ```csv
   p, role:ans-refresh, applications, get, */*, allow
   p, role:ans-refresh, applications, sync, */*, allow
   g, ans-refresh, role:ans-refresh
   ```

3. Restart the server so it reloads the account configuration:

   ```bash
   kubectl -n argocd rollout restart deploy/argocd-server
   kubectl -n argocd rollout status deploy/argocd-server --timeout=180s
   ```

4. Generate a token. Use the CLI after an admin login:

   ```bash
   kubectl -n argocd port-forward svc/argocd-server 18081:443
   argocd login localhost:18081 --username admin --password '<password>' --insecure
   argocd account generate-token --account ans-refresh
   ```

   Or use the API:

   ```bash
   ADMIN_TOKEN=$(curl -sk https://127.0.0.1:18081/api/v1/session \
     -H 'Content-Type: application/json' \
     -d '{"username":"admin","password":"<password>"}' | jq -r .token)

   REFRESH_TOKEN=$(curl -sk -X POST \
     https://127.0.0.1:18081/api/v1/account/ans-refresh/token \
     -H "Authorization: Bearer ${ADMIN_TOKEN}" \
     -H 'Content-Type: application/json' \
     -d '{"id":"ans-refresh"}' | jq -r .token)
   ```

   The admin password is in `argocd-initial-admin-secret` until it is deleted.
   Use an existing admin account if the initial secret is gone.

5. Store the token in the Secret the chart reads:

   ```bash
   kubectl -n argocd create secret generic ans-argo-refresh-token \
     --from-literal=token="${REFRESH_TOKEN}" \
     --dry-run=client -o yaml | kubectl apply -f -
   ```

6. Point the chart at it and enable refresh:

   ```yaml
   argocd:
     refresh:
       enabled: true
       url: https://argocd-server.argocd.svc:443
       existingSecret: ans-argo-refresh-token
       tokenKey: token
       caSecret: argocd-secret   # default self-signed cert
       caKey: tls.crt
   ```

   For a self-signed Argo CD, `argocd-secret` contains the server certificate as
   `tls.crt`. Use `insecureSkipTLSVerify: true` only for a disposable test
   cluster.

7. Verify the token without printing it:

   ```bash
   curl -sk -o /dev/null -w '%{http_code}\n' \
     -H "Authorization: Bearer ${REFRESH_TOKEN}" \
     https://127.0.0.1:18081/api/v1/applications
   ```

   `200` is expected. The account needs `applications, get` for hard refresh
   and `applications, sync` for apply: ans hard-refreshes first to force a
   fresh render (cache bust), syncs with ordinary apply semantics (no
   prune/force/replace), waits for completion, then hard-refreshes again.


### Scoped plugin token bootstrap

By default the repo-server sidecar reads the backend root token. The chart can
instead bootstrap a scoped identity and Secret:

```yaml
argocd:
  pluginToken:
    bootstrap: true
    secretName: ""              # default <fullname>-plugin-token
    identityName: ans-plugin
    defaultViewer: true
    canRegisterApps: true
    bindings: {}                # project, project/env or project/env/secret -> viewer|editor when defaultViewer is false
    rotateOnUpgrade: false
```

The ans identity can also be created manually. Create it once and store it in a
Kubernetes Secret; never put it in Git. The token used by `ans generate` must be
allowed to register apps: grant `can_register_apps` and viewer access to every
referenced project/env/secret. `--admin` implies the capability; viewer/editor
bindings alone do not.

```bash
ans --token "$ROOT" token create --name ans-plugin --can-register-apps \
  --env payments/dev:viewer
```

The same field is available as `can_register_apps` on the identity API.

The post-install/post-upgrade Job waits for `/readyz`, validates an existing
token via `/v1/me`, then creates or rotates the identity and writes
`<fullname>-plugin-token`. The repo-server patch reads that Secret. Apply the
repo-server patch **after** the release completes; if the patch is applied first,
the sidecar waits on a missing Secret. The token never appears in values or
rendered manifests. `defaultViewer: true` grants read access to every project;
use explicit `bindings` with `defaultViewer: false` to narrow it.

The Argo CD API token used by refresh remains separate (`argocd.refresh.existingSecret`);
the chart does not create or manage Argo CD accounts.

After enabling on an existing installation, hard-refresh the ans applications
once (or let their next render register them) so the index is populated before
the first secret change. By default secret changes refresh (cache-busting hard
refresh), sync and wait, then refresh again, updating existing resources in
place; `syncTimeout` bounds how long ans waits for sync to finish. Set
`argocd.refresh.sync: false` for refresh-only behavior; manual-sync applications
then remain OutOfSync rather than being deployed until a human syncs them.

## Grammar

```
<ans:<project>/<env>/<secret>#<field>>
<ans:<project>/<env>/<secret>#<field>|<op>[|<op>...]
<secret#field>                 # only in a document carrying both annotations
<secret#field>|<op>...
```

The angle brackets delimit the token, which is useful inside a larger scalar. The bare `ans:<project>/<env>/<secret>#<field>` form is still accepted as an inline alias. This release replaces the old two-segment `ans:<project>/<secret>#<field>`, `ans:<project>#<field>` and `<field>` forms; old references are parse errors, so update manifests before upgrading.

Operations apply left to right and may take an argument and a selector:

| Operation | Meaning |
|---|---|
| `b64` | base64-encode |
| `url` | percent-encode |
| `json` | JSON-escape the value (no surrounding quotes) |
| `int`, `float`, `bool` | validate and canonicalize |
| `sha256sum` | lower-case hex SHA-256 |
| `jsonParse` | validate and compact JSON |
| `jsonPath(.a.b)` | evaluate a dot path against a JSON value |
| `yamlPath(.a.b)` | evaluate a dot path against a YAML value |
| `split(;).1` | split on a non-empty separator and take a zero-based element |

Escapes: `\ans:` produces a literal `ans:` anywhere; `\<ans:` produces a literal `<ans:` anywhere; `\<` produces a literal `<` inside an annotated document.

```yaml
data:
  password: <ans:payments/dev/database#password>
  dsn: postgres://app:<ans:payments/dev/database#password>@db:5432/app
  hashed: <ans:payments/dev/database#token|sha256sum>
  host: <ans:payments/dev/config#bundle|jsonPath(.db.host)>
  second: <ans:payments/dev/database#dsn|split(;).1>
```

### Annotation-scoped placeholders

A resource annotated with both a project and an environment may use short `<secret#field>` tokens:

```yaml
apiVersion: v1
kind: Secret
metadata:
  annotations:
    anchor-safe.github.io/project: payments
    anchor-safe.github.io/env: dev
data:
  password: <database#password|b64>
  host: <database#host>
```

Both annotations are required for the short form; a missing environment is a `invalid_reference` error. The annotations apply only to their own document; `<...>` text that does not match `<secret#field>` is left untouched. The annotation domain is provisional until the product owns a domain.

Base64-aware substitution: a string that is valid base64 and decodes to text containing `ans:` is resolved and re-encoded, so charts that apply `b64enc` before the plugin still work.

## Standalone configuration

Precedence: flags > `ANS_*` environment > config file > defaults.

| Flag | Environment | Config key |
|---|---|---|
| `--backend` | `ANS_BACKEND` | `backend` |
| `--token` | `ANS_TOKEN` | `token` |
| `--token-file` | `ANS_TOKEN_FILE` | `token_file` |
| `--config` | - | - |

```yaml
# ~/.config/ans/config.yaml, mode 0600
backend: http://ans-anchor-safe.argocd.svc:80
token: <token>
```

Keep this file outside repositories: it carries a token. A file named
`ans.yaml` in a repository is not read by the plugin.

## Failure modes

The plugin is fail-closed: any failure emits nothing and fails the sync.

| Code | Cause | Fix |
|---|---|---|
| `invalid_reference` | malformed `<ans:...>`/`ans:` token, an unclosed wrapper, or a reference in a mapping key | fix the token |
| `unsupported_op` | unknown operation | use a supported operation |
| `invalid_op_argument` | missing, extra or unbalanced argument | fix the operation |
| `index_out_of_range` | `split` selector beyond the produced elements | fix the index |
| `too_many_references` | more than 256 distinct references | split the application |
| `reference_not_found` | backend does not have the project, environment, secret or field | create it or fix the name |
| `forbidden` | the token has no binding for the project, environment or secret | grant access or fix the token |
| `unauthenticated` | token rejected | align the sidecar Secret with the backend |
| `backend_unavailable` | backend down or unreachable | check the Service and `/readyz` |
| `invalid_yaml` | the rendered source is not YAML | fix the chart or manifest |

Helm and Helm-repository failures are returned as `helm failed: ...` and fail the
sync. Check the repository URL, chart, version, mounted credentials and the
writable Helm home.

## Security notes

- The plugin holds no key; it only receives values from the backend over HTTP.
- Helm mode resolves values before Helm. A single values file travels through stdin; multiple files use short-lived `0600` temp files that are removed on success and failure. Do not put plaintext secrets in git.
- Helm repository credentials are mounted read-only and passed to Helm as flags; they are never logged. The chart mounts the Helm home as a writable emptyDir.
- Values pass through Argo's renderer and cache. Run a dedicated Argo CD instance for secret-heavy applications, restrict access to Redis and the repo-server, and keep them off untrusted networks.
- The plugin image runs as UID 999 and only needs network access to the backend Service.
- The annotation domain is provisional; renaming it is a breaking change for annotated resources.

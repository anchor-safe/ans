# Argo CD Integration

The `ans` plugin resolves Anchor Safe references at render time. It is a thin client of the backend: it holds no key, never writes files, and takes exactly one backend call per render.

The same binary works outside Argo:

```bash
helm template app ./chart | ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN"
ans generate --path ./manifests   # detects Helm, Kustomize or plain YAML
```

## Install

1. Build and push both images:

```bash
docker build -f deploy/backend/Dockerfile -t registry.example.com/anchor-safe/ans-backend:0.1.0 .
docker build -f deploy/plugin/Dockerfile  -t registry.example.com/anchor-safe/ans-plugin:0.1.0  .
docker push registry.example.com/anchor-safe/ans-backend:0.1.0
docker push registry.example.com/anchor-safe/ans-plugin:0.1.0
```

2. Install the chart **into the Argo CD namespace** when the integration is enabled, so the sidecar can read the token Secret:

```bash
helm upgrade --install ans deploy/helm -n argocd \
  --set image.repository=registry.example.com/anchor-safe/ans-backend \
  --set argocd.enabled=true \
  --set argocd.pluginImage.repository=registry.example.com/anchor-safe/ans-plugin
```

The first start generates the key at `/keys/master.key` on its own PVC and a 32-character token in `ans-anchor-safe-token`. No unseal, no manual key generation.

3. Patch the repo-server (the chart cannot own a third-party Deployment):

```bash
kubectl -n argocd get configmap ans-anchor-safe-repo-server-patch \
  -o jsonpath='{.data.patch\.yaml}' \
  | kubectl -n argocd patch deployment argocd-repo-server --patch-file /dev/stdin
```

Re-apply this patch **after every Argo CD upgrade**; an upgrade recreates the Deployment and drops the sidecar.

4. Add an empty `ans.yaml` to each application repository that should use the plugin. Applications without it render natively.

## Source kinds

`ans generate` picks the renderer in this order:

| Condition | Renderer |
|---|---|
| `Chart.yaml` in the source directory | `helm template` (values from `ARGOCD_ENV_HELM_VALUES_FILES`) |
| `kustomization.yaml`, `kustomization.yml` or `Kustomization` | `kustomize build` |
| otherwise | every top-level `*.yaml`/`*.yml` in sorted order, marker file excluded |

Remote Helm chart repositories are not supported in this version.

## Grammar

```
<ans:<project>/<secret>#<field>>
<ans:<project>/<secret>#<field>|<op>[|<op>...]
<secret#field>                 # only in a document carrying the project annotation
<secret#field>|<op>...
```

The angle brackets delimit the token, which is useful inside a larger scalar. The bare `ans:<project>/<secret>#<field>` form is still accepted as an inline alias. This release replaces the old `ans:<project>#<field>` and `<field>` forms; old references are parse errors, so update manifests before upgrading.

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
  password: <ans:payments/database#password>
  dsn: postgres://app:<ans:payments/database#password>@db:5432/app
  hashed: <ans:payments/database#token|sha256sum>
  host: <ans:payments/config#bundle|jsonPath(.db.host)>
  second: <ans:payments/database#dsn|split(;).1>
```

### Annotation-scoped placeholders

A resource annotated with the project may use short `<secret#field>` tokens:

```yaml
apiVersion: v1
kind: Secret
metadata:
  annotations:
    anchor-safe.github.io/project: payments
data:
  password: <database#password|b64>
  host: <database#host>
```

The annotation applies only to its own document; `<...>` text that does not match `<secret#field>` is left untouched. The annotation domain is provisional until the product owns a domain.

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
# ans.yaml, mode 0600
backend: http://ans-anchor-safe.argocd.svc:80
token: <token>
```

## Failure modes

The plugin is fail-closed: any failure emits nothing and fails the sync.

| Code | Cause | Fix |
|---|---|---|
| `invalid_reference` | malformed `<ans:...>`/`ans:` token, an unclosed wrapper, or a reference in a mapping key | fix the token |
| `unsupported_op` | unknown operation | use a supported operation |
| `invalid_op_argument` | missing, extra or unbalanced argument | fix the operation |
| `index_out_of_range` | `split` selector beyond the produced elements | fix the index |
| `too_many_references` | more than 256 distinct references | split the application |
| `reference_not_found` | backend does not have the project, secret or field | create it or fix the name |
| `forbidden` | the token has no binding for the project/secret | grant access or fix the token |
| `unauthenticated` | token rejected | align the sidecar Secret with the backend |
| `backend_unavailable` | backend down or unreachable | check the Service and `/readyz` |
| `invalid_yaml` | the rendered source is not YAML | fix the chart or manifest |

## Security notes

- The plugin holds no key; it only receives values from the backend over HTTP.
- Values pass through Argo's renderer and cache. Run a dedicated Argo CD instance for secret-heavy applications, restrict access to Redis and the repo-server, and keep them off untrusted networks.
- The plugin image runs as UID 999 and only needs network access to the backend Service.
- The annotation domain is provisional; renaming it is a breaking change for annotated resources.

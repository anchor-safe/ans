# GitLab CI example: one job renders and applies

This example keeps a single GitLab CI job (`deploy`). It renders a template
with `ans resolve` and immediately pipes/applies the result with `kubectl`.
There is no separate render job, no artifact containing secrets, and no new
backend API.

## 1. Prepare the deploy image

The job needs `ans` and `kubectl` (and `helm` if you deploy charts). Build the
optional tiny image from [`Dockerfile`](Dockerfile) and push it to your
registry:

```bash
docker build -t registry.example.com/devops/ans-deploy:0.8.0 examples/gitlab-ci
docker push registry.example.com/devops/ans-deploy:0.8.0
```

It copies `/usr/local/bin/ans` from the released
`ghcr.io/anchor-safe/ans-backend:0.8.0` image into `alpine/k8s:1.31.0`.
Alternatively, copy the same binary into your existing deploy image.

## 2. Configure GitLab CI/CD Variables

Create a scoped read-only identity for the pipeline:

```bash
ans token create --name gitlab-ci --env payments/prod:viewer
```

Store the returned token as a **Masked** and **Protected** GitLab CI/CD
Variable named `ANS_TOKEN`; do not commit it or pass it with `--token` on the
command line. Add these non-secret variables as well (or set them in the
project's CI/CD settings):

| Variable | Example | Purpose |
|---|---|---|
| `ANS_BACKEND` | `https://ans.example.com` | Anchor Safe API URL |
| `ANS_DEPLOY_IMAGE` | `registry.example.com/devops/ans-deploy:0.8.0` | Job image |
| `KUBE_NAMESPACE` | `payments` | Target namespace |

Existing non-secret environment variables can stay in GitLab CI/CD Variables.
Secret values should live in Anchor Safe instead of GitLab Variables; the
template uses `<ans:project/env/secret#field>` placeholders.

Protect the branch/environment that can use the token. If `ANS_TOKEN_FILE` is
preferred, mount the token as a GitLab File variable and set `ANS_TOKEN_FILE`
to its path; the `ans` CLI accepts either.

## 3. Use the example files

Copy [`manifest.yaml.tpl`](manifest.yaml.tpl) to your repository as
`deploy/manifest.yaml.tpl` (or adjust the path in the job), then copy
[`.gitlab-ci.yml`](.gitlab-ci.yml) to the repository root and adjust the
`rules:` branch condition.

Seed the example fields if you want to try it locally:

```bash
ans project create payments
ans env create payments prod
ans secret create payments/prod/database
ans set payments/prod/database#user --value app
ans set 'payments/prod/database#password' --value 's3cr3t-value'
```

The job runs:

```bash
set -euo pipefail
set +x
umask 077
rendered="$CI_PROJECT_DIR/.ans-rendered.yaml"
trap 'rm -f "$rendered"' EXIT
ans resolve < deploy/manifest.yaml.tpl > "$rendered"
kubectl apply -n "$KUBE_NAMESPACE" -f "$rendered"
```

`ans resolve` fails closed (non-zero exit) when a reference is missing, access
is denied, the token is invalid, or the backend is unavailable; `set -euo
pipefail` stops the job before `kubectl apply`. Secret values are never printed
by the job and the rendered file is removed on exit. Do not add it to
`artifacts:` or `cache:` and do not enable `CI_DEBUG_TRACE`.

## Helm variant (still one job)

Resolve a values template, deploy, and clean up in the same job:

```yaml
deploy:
  stage: deploy
  image: "$ANS_DEPLOY_IMAGE"
  variables:
    ANS_BACKEND: "https://ans.example.com"
  script:
    - set -euo pipefail
    - set +x
    - umask 077
    - rendered="$CI_PROJECT_DIR/.ans-values.yaml"
    - trap 'rm -f "$rendered"' EXIT
    - ans resolve < deploy/values.yaml.tpl > "$rendered"
    - helm upgrade --install "$APP_NAME" deploy/chart -n "$KUBE_NAMESPACE" -f "$rendered"
```

For Helm and Kustomize sources, `ans generate --path .` can detect the source
kind, render it, and resolve references in one pass when the required tooling
is in the image.

## Non-YAML templates

`ans resolve` is designed for YAML streams. For a plain `.env` or arbitrary
config template, fetch individual fields in the same job without putting the
value on the command line or in an artifact:

```bash
set -euo pipefail
set +x
umask 077
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
ans get payments/prod/database#password > "$tmp/db-password"
DB_PASSWORD="$(cat "$tmp/db-password")" envsubst < deploy/app.env.tpl > "$tmp/app.env"
# use "$tmp/app.env" for this job and remove it via the trap
```

If you need many templates of this kind, prefer adding a generic render mode to
`ans` rather than spreading `envsubst` scripts.

## Validate references and record usage

Before deploying, validate that every `<ans:...>` reference resolves without printing values:

```bash
ans check < deploy/manifest.yaml.tpl
```

The check uses `POST /v1/check` (audit op `check`), returns `ok` on success, and maps missing/forbidden/invalid refs to non-zero exit codes. Pass a token with `--can-register-apps` (and view access to the referenced secrets) if the pipeline should register its usage location and owner for the **Used by** panel:

```bash
ans usage register --kind gitlab --name "$CI_PROJECT_PATH" \
  --namespace "$CI_PROJECT_NAMESPACE" --repo "$CI_PROJECT_URL" \
  --path .gitlab-ci.yml --revision "$CI_COMMIT_SHA" --owner platform \
  payments/prod/database#user payments/prod/database#password
```

Use the same `--kind`, `--name`, `--namespace`, `--repo` and `--path` with `--clear` when the pipeline stops using the secret. Keep the registration token scoped to the referenced secrets; `registered_by` is recorded from the token automatically.

## Security checklist

- One scoped `viewer` token per pipeline/project; rotate with `ans token rotate`.
- `ANS_TOKEN` is Masked + Protected; never echoed; `set +x` is in the job.
- No rendered secret files in artifacts/cache; temporary files use `umask 077`
  and are removed by `trap`.
- Template secret fields in Kubernetes Secrets use `|b64` in `data:` when values
  may contain YAML-special characters.
- Keep the backend reachable over HTTPS from the runner and verify TLS
  normally; do not disable certificate checks.

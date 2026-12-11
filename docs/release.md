# Release and CI

Anchor Safe publishes container images and the Helm chart from GitHub Actions.
There is no separate registry configuration in the repository; the workflow
uses the GitHub token and the repository owner.

## CI

`.github/workflows/ci.yml` runs on pull requests, pushes to `master`, and manual
dispatch:

- `go test -race ./...`, `go vet ./...`, `go build ./...`
- UI `npm ci`, `npm run build`, `npm test`
- `helm lint` and `helm template` with and without Helm credentials
- backend and plugin image builds (no push)

## Release

`.github/workflows/release.yml` runs on a `v*` tag. It:

1. Verifies the tag, `deploy/helm/Chart.yaml` `version`/`appVersion`, and
   `deploy/plugin/versions.env` `ANS_VERSION` all match.
2. Builds and pushes `linux/amd64` and `linux/arm64` images. The Dockerfiles build on the host platform and cross-compile Go; Helm/Kustomize follow `TARGETARCH`, so no target-arch toolchain runs under QEMU:
   - `ghcr.io/<owner>/ans-backend:<version>`
   - `ghcr.io/<owner>/ans-plugin:<version>`
   - `latest` tags for both
3. Packages and pushes the chart:
   - `oci://ghcr.io/<owner>/charts/anchor-safe:<version>`
4. Signs both images and the chart with cosign keyless signing (GitHub OIDC).
5. Attaches the chart package, checksums, and image digests to the GitHub
   Release.

`<owner>` is the lower-cased GitHub repository owner (`anchor-safe` for this
repository).

## Verify a release

Images and the chart carry keyless cosign signatures and build provenance. SBOMs
are published as registry attestations.

```bash
cosign verify \
  --certificate-identity-regexp 'https://github.com/anchor-safe/ans/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/anchor-safe/ans-backend@sha256:<digest>

cosign verify \
  --certificate-identity-regexp 'https://github.com/anchor-safe/ans/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/anchor-safe/charts/anchor-safe:0.7.0
```

`dist/image-digests.txt` in the GitHub Release records the digests. Pin
production deployments by digest instead of a mutable tag.

## Versioning

The release tag is the source of truth. Keep these equal before tagging:

- tag `vX.Y.Z`
- `deploy/helm/Chart.yaml` `version`
- `deploy/helm/Chart.yaml` `appVersion`
- `deploy/plugin/versions.env` `ANS_VERSION`

`deploy/plugin/versions.env` also pins Helm and Kustomize for the plugin image;
the release workflow passes them as build arguments.

```bash
git tag v0.7.0
git push origin v0.7.0
```

## Install from GHCR

The chart defaults already point at `ghcr.io/anchor-safe`; override the
repositories only for a mirror or a local build. The public packages need no
registry login.

```bash
helm upgrade --install ans oci://ghcr.io/anchor-safe/charts/anchor-safe \
  --version 0.7.0 \
  -n argocd \
  --set argocd.enabled=true
```

When `argocd.enabled=true`, install the chart into the Argo CD namespace and
apply the repo-server patch after every Argo CD upgrade, as described in
`docs/argo.md`.

## Package visibility

The `ans-backend`, `ans-plugin` and `charts/anchor-safe` packages are public, so
consumers pull the images and the chart without authenticating.

New packages are private by default. If a package is recreated or published under
a new name, make it public once: open the organization's **Packages** tab, choose
the package, open **Package settings**, and under **Danger Zone** choose
**Change visibility → Public**. This cannot be undone, and GitHub has no API for
this step.

A mirror or fork that keeps its packages private needs
`helm registry login ghcr.io -u <github-user>` for the chart and image pull
secrets for the backend and repo-server pods. The chart currently has no
`imagePullSecrets` value, so a private-package deployment needs a manual patch
or a chart extension.

## Local equivalents

```bash
docker build -f deploy/backend/Dockerfile -t ghcr.io/anchor-safe/ans-backend:0.7.0 .
docker build -f deploy/plugin/Dockerfile  -t ghcr.io/anchor-safe/ans-plugin:0.7.0  .
helm package deploy/helm --destination dist --version 0.7.0 --app-version 0.7.0
helm push dist/anchor-safe-0.7.0.tgz oci://ghcr.io/anchor-safe/charts
```

Use the same version checks locally before tagging; the release workflow will
reject mismatches.

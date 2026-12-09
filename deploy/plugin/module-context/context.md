# deploy/plugin — Argo CD CMP image

## Purpose

Build the `ans` binary plus pinned Helm/Kustomize into the CMP sidecar image, and
define the ConfigManagementPlugin generate contract.

## Responsibilities

- Owns: plugin image build, pinned tool versions, CMP plugin definition.
- Does not own: the repo-server sidecar patch (Helm chart) or Argo itself.

## How it works

- `Dockerfile` builds `ans` on `$BUILDPLATFORM` with `GOARCH=$TARGETARCH`, fetches Helm/Kustomize for the target architecture, and runs as UID 999.
- `plugin.yaml` defines `ans` with a generate command only; Argo CD selects it
  from `plugin.name`, and runs `ans generate`.
- `versions.env` pins Helm, Kustomize and the ans plugin release version.
- Remote Helm and Helm credentials are driven by `HELM_*`/`ANS_HELM_*` env;
  values are resolved before Helm and output after.

## Key files

- `Dockerfile`, `plugin.yaml`, `versions.env`.

## Contracts

- Plugin name is `ans` (no `spec.version`); there is no discovery rule, so every
  Application must set `plugin.name: ans`. A leftover `ans.yaml` is ignored by
  Argo CD and skipped by the plain renderer.
- The image holds no key and never logs values.
- Helm home and credential mounts are provided by the repo-server patch.

## Gotchas

- Keep Dockerfile ARG defaults in sync with `versions.env`.
- Do not give `TARGETARCH` a default value or buildx will compile for amd64; use `${TARGETARCH:-amd64}` inside RUN when a local fallback is needed.
- Avoid target-arch RUN steps in the final stages; fetch tools on the build platform and copy them, or multi-arch builds need QEMU.
- Remote charts use HTTP(S) Helm repos; OCI is not supported.
- A values file is pre-resolved; missing fields are still registered for refresh.

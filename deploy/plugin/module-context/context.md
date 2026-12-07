# deploy/plugin — Argo CD CMP image

## Purpose

Build the `ans` binary plus pinned Helm/Kustomize into the CMP sidecar image, and
define the ConfigManagementPlugin discovery/generate contract.

## Responsibilities

- Owns: plugin image build, pinned tool versions, CMP plugin definition.
- Does not own: the repo-server sidecar patch (Helm chart) or Argo itself.

## How it works

- `Dockerfile` builds `ans` and installs pinned Helm/Kustomize as UID 999.
- `plugin.yaml` defines `ans`, discovers `**/ans.yaml`, and runs `ans generate`.
- `versions.env` pins Helm, Kustomize and the ans plugin release version.
- Remote Helm and Helm credentials are driven by `HELM_*`/`ANS_HELM_*` env;
  values are resolved before Helm and output after.

## Key files

- `Dockerfile`, `plugin.yaml`, `versions.env`.

## Contracts

- Plugin name is `ans` (no `spec.version`); discovery marker is exactly
  `ans.yaml`.
- The image holds no key and never logs values.
- Helm home and credential mounts are provided by the repo-server patch.

## Gotchas

- Keep Dockerfile ARG defaults in sync with `versions.env`.
- Remote charts use HTTP(S) Helm repos; OCI is not supported.
- A values file is pre-resolved; missing fields are still registered for refresh.

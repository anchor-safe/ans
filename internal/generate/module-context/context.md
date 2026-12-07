# internal/generate — source detection and rendering

## Purpose

Render a local Helm, Kustomize or plain-YAML source, or a chart from a remote
Helm repository, before reference resolution.

## Responsibilities

- Owns: `Detect`, `Render`, `RenderLocal`, `RenderRemote`, Helm/kustomize
  invocation and value-file/stdin plumbing.
- Does not own: value resolution (cmd/ans), credentials (cmd/ans), or Argo.

## How it works

- `Detect` chooses local Chart.yaml, kustomization or sorted plain YAML.
- `RenderLocal` accepts an optional values stdin stream; `RenderRemote` uses
  `helm template --repo` with credentials passed by the caller.
- `cmd/ans` pre-resolves values and post-resolves the returned stream.

## Key files

- `generate.go`, `credentials.go`.

## Contracts

- `Kind` values: `helm`, `helm-remote`, `kustomize`, `plain`.
- Helm commands use `--include-crds`; values files preserve order.
- Remote mode is only selected when `HELM_REPO_URL` is set.

## Gotchas

- Helm errors return no stdout.
- Credential errors are fail-closed.
- A local chart's own values.yaml is auto-loaded; an explicit app values file
  must be passed.

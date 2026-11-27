# Remote Helm Charts with Pre-Render Values

## Scope Snapshot

- In scope: render a chart from a private Helm repository and resolve `<ans:...>` references in values before Helm, then in the rendered stream.
- Out of scope: OCI charts, passwork data-migration automation, inline `HELM_VALUES`/`HELM_SETTINGS` unless confirmed, API/schema/UI changes.

## Goal

An Argo CD CMP application keeps a private values repository while pulling its chart from a private Helm repository, and Anchor Safe references resolve before Helm transforms values. Operators migrate off the passwork plugin without copying Helm credentials into Application specs, and third-party charts using `b64enc`, `sha256sum`, `quote`, or concatenation receive the real secret.

## Primary User Flow

1. An Application points at a private git path with `ans.yaml` and values; `plugin.env` names the private Helm repo, chart, and version.
2. The CMP resolves values, runs `helm template` with the private chart and credentials, then resolves leftovers in the rendered output.
3. Argo receives manifests built from the real secret; any missing repo/chart/credential/reference/backend fails the render closed with no partial output.

## Scope

- `cmd/ans generate` remote mode, values pre-processing, post-render resolution, and the credential resolver.
- Chart wiring for the CMP sidecar and migration documentation.

## Context

- Argo CD clones the private git source with its own credentials; `ans` needs no git credentials.
- The existing resolver, backend token, grammar, and audit behavior remain unchanged; the plugin image ships Helm v3.18.4 and has a writable `/tmp`.
- The private Helm credential Secret already mounted into the passwork sidecar can be mounted into the `ans` sidecar.
- One values file is typical; multiple files must still work.

## Dependencies

- Existing `internal/resolve` grammar/operations and `internal/client` backend access.
- Helm CLI in the plugin image; no new Go Helm SDK dependency.
- Argo CD CMP sidecar and the existing repo-server patch.

## Requirements

- RQ-001 Remote mode is selected when `HELM_REPO_URL` and `HELM_CHART_NAME` are set; local Helm/Kustomize/plain behavior is unchanged otherwise.
- RQ-002 Remote Helm accepts `HELM_VALUES_FILES` (semicolon list), falls back to `values.yaml`, and preserves file order.
- RQ-003 Values are resolved before Helm; one file is passed via stdin (`-f -`), multiple files use `0600` temp files that are always removed.
- RQ-004 The rendered Helm output is resolved again for references in chart templates or manifests.
- RQ-005 Credentials are read from a mounted directory with configurable file names: explicit envs, `HELM_CREDENTIALS_TYPE` → `<TYPE>_HELM_USERNAME`/`<TYPE>_HELM_PASSWORD`, or defaults `username`/`password`.
- RQ-006 Missing or ambiguous configured credentials fail closed; credentials are passed as `--username`/`--password` with optional TLS flags.
- RQ-007 Helm/renderer errors produce no stdout and no secret values in logs; no unresolved placeholder is emitted as a successful manifest.
- RQ-008 The deployment chart exposes Secret name, mount path, file names, default type, and TLS flags as values; no key names are hardcoded.
- RQ-009 Passwork-style env names are accepted during migration; docs explain `<pap:...>` → `<ans:...>`, Secret reuse, and cutover.

## Non-Goals

- OCI Helm registries (`oci://`).
- Passwork data export/import automation.
- Inline `HELM_VALUES`, `HELM_SETTINGS`, or `HELM_RELEASE_NAME` unless confirmed as used.
- Changes to the HTTP API, schema, audit, backup, or UI.
- Argo CD Helm post-renderers (not supported by Argo CD).
- Writing secret values to git, logs, audit, or persistent storage.

## Acceptance Criteria

### AC-001 Render a private remote Helm chart

- **Given** an app path with `ans.yaml`, a values file, and plugin env for a private Helm repo/chart/version
- **When** the CMP renders the application
- **Then** chart manifests are emitted, Helm received the configured credentials, and references are resolved
- Evidence: rendered output contains chart resources and no `<ans:...>` tokens.

### AC-002 Resolve values before chart transformations

- **Given** `password: <ans:demo/main#value>` and a chart template using `b64enc` or `sha256sum`
- **When** the application renders
- **Then** the output contains the encoded/hashed real secret, not the encoded/hashed placeholder
- Evidence: a test chart asserts the transformation result against the known backend value.

### AC-003 Resolve references left after Helm

- **Given** a reference that only appears in the rendered stream
- **When** the render completes
- **Then** the post-render resolver replaces it
- Evidence: the rendered manifest contains the backend value.

### AC-004 Configure credentials without hardcoded keys

- **Given** a mounted Secret whose key names come from chart values or `HELM_CREDENTIALS_TYPE`
- **When** remote Helm runs
- **Then** the matching files are read and passed to Helm
- Evidence: fake-Helm test asserts the expected `--username`/`--password`; missing/ambiguous keys fail closed.

### AC-005 Handle one and multiple values files safely

- **Given** one values file, or two values files
- **When** remote Helm renders
- **Then** one file is sent via stdin, multiple files are passed in order, and temp files are removed
- Evidence: fake-Helm test observes stdin or ordered `-f` args and verifies cleanup.

### AC-006 Preserve existing behavior and migration compatibility

- **Given** a local chart, Kustomize source, or passwork-style app
- **When** the feature is deployed
- **Then** local behavior is unchanged, passwork env names work, `<pap:...>` is not silently resolved, and no secret appears in logs
- Evidence: existing tests stay green; migration docs and a log-capture test cover the boundaries.

## Assumptions

- Argo CD owns git credentials for the values repository; `ans` needs none.
- The CMP sidecar can mount the existing Helm credential Secret and read it as files.
- The backend token in the sidecar can read the referenced projects/secrets.
- Values are valid YAML; a single values file is typical; the private Helm repository is HTTP(S), not OCI.
- Existing `ans` grammar/operations cover migrated placeholders; no backend API or stored-schema change is needed.

## Edge Cases

- Empty values file, missing `values.yaml`, or no values file: Helm chart defaults apply.
- Configured credential file missing, unreadable, or ambiguous: fail closed.
- Backend unavailable or reference forbidden: fail closed before a successful render.
- Chart/version missing or private repository rejects credentials: Helm error, no stdout.

## Open Questions

- Exact key names and current `HELM_CREDENTIALS_TYPE` in `pap-helm-we-on-credentials`.
- Are `HELM_VALUES`, `HELM_SETTINGS`, or `HELM_RELEASE_NAME` in use? If yes, add before cutover.
- Is the private Helm repository HTTP(S) or OCI?
- Is a temporary `<pap:...>` compatibility alias required, or is explicit placeholder migration acceptable?
- How will passwork secrets be exported/imported into Anchor Safe?

# Anchor Safe: Argo CD Placeholder Resolution

## Scope Snapshot

- In scope: an `ans resolve` render filter that turns `ans:<name>#<field>` references into values, plus the Argo CD config-management plugin and a single-node Helm install that wires it.
- Out of scope: replication, the web UI, per-project authorization, value versioning, caching between renders.

## Goal

A platform engineer keeps secret references — not values — in Git. Argo CD renders the chart or manifests, the plugin resolves every reference through the Anchor Safe backend in one batch, and the application receives real values. If any reference cannot be resolved, the sync fails and nothing partial is applied.

## Primary User Flow

1. Starting point: `secret-core` is installed and holds at least one project with fields.
2. The operator adds `ans.yaml` to the application repository and writes references in `values.yaml` or manifests.
3. Argo CD renders the source; the plugin collects all references and calls the backend once.
4. Outcome: the applied resources contain the resolved values and the pod can consume them.
5. Failure path: a missing project, missing field, unknown operation, bad token or unavailable backend fails the render with a non-empty error; Argo shows a failed sync and applies nothing.

## User Stories

- P1 Story: as the operator, I reference `ans:payments#db-password` in a chart and sync it, so that no plaintext enters Git.
- P1 Story: as the operator, a typo in a reference fails the sync loudly, so that I never deploy a half-resolved application.
- P2 Story: as the operator, the same reference works in a plain manifest and inside a larger string such as a connection URL.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-005`, `AC-006` first: substitution in values and manifests, and refusal on a malformed or missing reference.

## First Deployable Outcome

`ans resolve` works as a stdin-to-stdout filter on a locally rendered manifest. The Helm chart then installs the backend, its storage and key, and the repo-server sidecar; an end-to-end sync in `kind` proves the path.

## Scope

- Placeholder grammar, operations, escaping and YAML-aware substitution.
- Base64-aware substitution so charts that pre-encode values still resolve.
- Batch resolution against the existing `POST /v1/resolve` contract.
- Argo CD config-management plugin that activates only on a marker file.
- Helm chart: backend Deployment, PVC, auto-generated key Secret, plugin sidecar patch for `argocd-repo-server`.
- Documentation for the install, the grammar and the failure modes.

## Context

- Depends on the archived `secret-core` feature for the resolve API, its error codes and the bearer-token authentication.
- The backend returns all values or none; the plugin must preserve that property end to end.
- Argo CD runs the plugin inside `argocd-repo-server`; every value the plugin returns is visible to Argo's own processes and cache. This is inherent to render-time resolution and is accepted for this feature.
- The chart in this feature is single-node because replication is a separate feature; the install shape must not depend on something that `raft-ha` will remove.

## Dependencies

- Cross-spec: `secret-core` — `POST /v1/resolve`, error envelope, bearer auth, limits (256 references, 1 MiB body).
- Platform: Argo CD with sidecar config-management plugin support; a repository where the operator may patch `argocd-repo-server` or apply the chart's patch.
- Tooling inside the plugin image: `helm` and `kustomize` binaries at pinned versions.

## Requirements

- RQ-001 The resolve filter recognizes references of the form `ans:<name>#<field>` and `ans:<name>#<field>|<op>[|<op>...]`, where an operation may carry an argument and a selector as defined in RQ-018.
- RQ-002 A reference is substituted wherever it appears inside a YAML string, including connection URLs and other surrounding text.
- RQ-003 Operations are applied left to right. The supported set is `b64`, `url`, `json`, `int`, `float`, `bool`, `sha256sum`, `jsonParse`, `jsonPath(<expr>)`, `yamlPath(<expr>)` and `split(<sep>).<index>`; any other operation, argument or selector is an error.
- RQ-004 A backslash-prefixed reference (`\ans:<name>#<field>`) is emitted literally and is not resolved.
- RQ-005 Substitution is YAML-aware: document structure, quoting and block scalars are preserved, and a substituted value is never re-parsed as YAML.
- RQ-006 If a string is valid base64 and the decoded bytes contain a reference, the decoded content is substituted and the result is re-encoded as base64.
- RQ-007 Resolution is all-or-nothing: if any reference is malformed, missing or rejected, the filter emits no manifests and exits non-zero.
- RQ-008 One render produces at most one resolve request to the backend, regardless of the number of references.
- RQ-009 The plugin authenticates with a bearer token; a missing or rejected token fails the render with a message that names the cause and not the value.
- RQ-010 The plugin activates only when the source contains `ans.yaml`; other applications render with their native tooling.
- RQ-011 One Helm install produces the backend, its PVC, its automatically generated key Secret, and the repo-server sidecar, without manual unseal or key generation.
- RQ-012 The plugin never writes values to stdout, stderr or files; values exist only in the rendered stream.
- RQ-013 The plugin preserves the render order and document boundaries of its input.
- RQ-014 When the backend is unreachable or returns an error, the render fails closed with a message that identifies the failing references.
- RQ-015 The plugin selects the renderer in this order: local Helm chart (`Chart.yaml`), Kustomize (`kustomization.yaml`, `kustomization.yml` or `Kustomization`), otherwise plain YAML; a plain-YAML source renders every `*.yaml` and `*.yml` file in the source directory in sorted order.
- RQ-016 A resource annotated with `anchor-safe.github.io/project: <project>` may use generic placeholders `<field>` and `<field|<op>...>`; they resolve against that project without repeating its name.
- RQ-017 Generic placeholders are scoped to the annotated document. Text in `<...>` that does not match the field grammar is left untouched, `\<field>` is emitted as `<field>`, and a generic placeholder that does match but has no value is an error.
- RQ-018 `sha256sum` returns the lower-case hex SHA-256 of the value; `jsonParse` validates and compacts a JSON value; `jsonPath(<expr>)` and `yamlPath(<expr>)` evaluate a path expression against the current value; `split(<sep>).<index>` splits on a non-empty separator and selects a zero-based element. An out-of-range index or an invalid expression is an error.
- RQ-019 Annotation-based resolution applies only to the document that carries the annotation; it never leaks to sibling documents in the same stream.
- RQ-020 The `ans` CLI resolves the backend URL and token from flags, `ANS_*` environment variables or a configuration file, in that precedence order; the same resolution applies to every command, so `ans resolve` and `ans generate` work in CI and locally without Argo.

## Non-Goals

- Value versioning, `@N` pinning or a lock file.
- Remote Helm chart repositories and chart credentials (`HELM_REPO_URL`, `HELM_SETTINGS`); only charts already present in the source directory are rendered.
- Multi-cluster routing: one backend per Argo installation in this feature.
- Per-application or per-project authorization.
- Caching resolved values between renders.
- Generating random secrets or writing Kubernetes `Secret` objects.
- A general templating language, conditionals or loops in references.
- Replication, high availability, backups.
- A web UI.

## Acceptance Criteria

### AC-001 Resolve a placeholder from chart values

- Why this matters: this is the primary workflow the feature exists for.
- **Given** a chart whose `values.yaml` contains `db.password: ans:payments#db-password` and an application with `ans.yaml`
- **When** Argo CD renders and syncs the application
- **Then** the applied resource contains the stored value and the pod can read it
- Evidence: `kubectl get` of the applied object and a pod-level read, with no plaintext in Git.

### AC-002 Resolve placeholders in plain manifests

- Why this matters: not every application is a chart, and a source may be a directory of YAML files.
- **Given** an application source with no `Chart.yaml` and no `kustomization.yaml`, containing several `*.yaml` files with `API_KEY: ans:payments#stripe-key`
- **When** the application is rendered through the plugin
- **Then** every document is rendered in sorted file order, the applied manifest contains the value, and no input file is skipped
- Evidence: rendered output covers all input documents, and the applied object contains the value.

### AC-003 Resolve inside surrounding text

- Why this matters: connection strings are the most common real use.
- **Given** a value `postgres://app:ans:payments#db-password@db:5432/app`
- **When** the application is rendered
- **Then** only the reference is replaced and the surrounding text is byte-identical
- Evidence: rendered string compared against the expected DSN.

### AC-004 Apply operations in order

- Why this matters: `Secret.data` needs base64 and typed values need casting.
- **Given** references `ans:payments#db-password|b64`, `ans:payments#db-port|int` and `ans:payments#db-url|url`
- **When** the application is rendered
- **Then** the base64 value decodes to the stored secret, the port is an integer, and the URL is percent-encoded
- Evidence: decoded manifest values and a typed comparison.

### AC-005 Reject an unknown operation

- Why this matters: a typo must not silently ship a wrong value.
- **Given** a reference with `|sha256` or another unsupported operation
- **When** the render runs
- **Then** it exits non-zero, names the invalid operation, and emits no manifests
- Evidence: process exit code and stderr message without the value.

### AC-006 Missing project or field fails without partial output

- Why this matters: a half-resolved application is worse than a failed sync.
- **Given** references to one existing field and one missing field
- **When** the render runs
- **Then** it exits non-zero, lists the missing references, and emits no documents
- Evidence: empty stdout, exit code, and the listed reference names.

### AC-007 Escaped references stay literal

- Why this matters: documentation and fixtures occasionally need the literal text.
- **Given** a string containing `\ans:payments#db-password`
- **When** the render runs
- **Then** the output contains `ans:payments#db-password` with the backslash removed and no substitution
- Evidence: rendered string comparison.

### AC-008 Base64-aware substitution

- Why this matters: many charts encode secret values with `b64enc` before the plugin sees them.
- **Given** a chart that renders `password: {{ .Values.db.password | b64enc }}` where the value is a reference
- **When** the application is rendered
- **Then** the manifest is valid base64 and decoding it yields the stored secret
- Evidence: `base64 -d` of the rendered field.

### AC-009 One batch request per render

- Why this matters: per-placeholder requests would make syncs slow and the audit noisy.
- **Given** an application with at least twenty distinct references
- **When** it is rendered
- **Then** the backend audit shows exactly one resolve event for that render
- Evidence: audit line count and the request id recorded in the plugin log.

### AC-010 Backend failure fails the render closed

- Why this matters: a broken backend must not produce an application with placeholder text.
- **Given** a valid application and a backend that is unavailable, or a wrong token
- **When** the render runs
- **Then** it exits non-zero with a message naming the cause, and Argo applies nothing
- Evidence: exit code, stderr, and the Argo application status.

### AC-011 Plugin output never contains a value in its diagnostics

- Why this matters: CI and Argo logs are widely readable.
- **Given** a successful render of a secret value
- **When** the plugin stderr and Argo repo-server logs are searched for that value
- **Then** it appears in none of them
- Evidence: search output with zero matches.

### AC-012 One Helm install and one sync in kind

- Why this matters: this proves the packaging story, not just the filter.
- **Given** a clean `kind` cluster and a local image
- **When** the operator installs the chart with the Argo integration enabled and syncs a demo application
- **Then** the backend is ready, the key was generated automatically, the sidecar is present, and the demo application is synced and healthy
- Evidence: `kubectl get` output, `/readyz`, and the synced application in Argo.

### AC-013 Plugin activates only on the marker

- Why this matters: the plugin must not hijack applications that do not use it.
- **Given** two applications, one with `ans.yaml` and one without
- **When** both are rendered
- **Then** only the first goes through the resolve filter and the second renders with its native tooling unchanged
- Evidence: render logs and identical output for the second application.

### AC-014 Generic placeholders via annotation

- Why this matters: repeating the project in every field is noisy in resources with many fields.
- **Given** a Secret annotated `anchor-safe.github.io/project: payments` with `data.password: <db-password|b64>`
- **When** the application is rendered
- **Then** the value comes from `payments#db-password`, is base64-encoded, and the annotation is preserved in the output
- Evidence: decoded field value and the annotation still present on the applied object.

### AC-015 Annotation scope and escaping

- Why this matters: `<...>` is common text; resolution must not leak or corrupt it.
- **Given** three documents: one annotated with `<db-password>`, one without the annotation and with the same token, and one annotated with `\<db-password>`
- **When** the stream is rendered
- **Then** the first resolves, the second is byte-identical to its input, and the third contains the literal `<db-password>`
- Evidence: per-document diff of input and output.

### AC-016 Extended operations

- Why this matters: hashing, structured extraction and delimited fields are common in real manifests.
- **Given** references `ans:payments#token|sha256sum`, `ans:payments#bundle|jsonParse|jsonPath(.db.host)`, `ans:payments#config|yamlPath(.spec.port)` and `ans:payments#dsn|split(;).1`
- **When** the stream is rendered
- **Then** each output equals the expected hash, host, port and second segment respectively
- Evidence: rendered values compared against fixed expectations.

### AC-017 Invalid operations fail closed

- Why this matters: a bad index or expression must not silently produce the wrong half of a value.
- **Given** `ans:payments#dsn|split(;).9` (out of range), `split()` (empty separator), `jsonPath(` (unbalanced), and `sha256sum(x)` (argument on a no-argument operation)
- **When** the stream is rendered
- **Then** the render exits non-zero, names the operation, and emits no documents
- Evidence: exit code, stderr message and empty stdout.

### AC-018 Standalone CLI configuration

- Why this matters: CI and local runs must not depend on Argo or on repeating flags.
- **Given** a config file with backend and token, and/or `ANS_BACKEND`/`ANS_TOKEN` in the environment, and no flags
- **When** the operator runs `ans resolve` on a fixture or `ans generate` in a directory
- **Then** values resolve without Argo; a conflicting flag wins over the environment, and the environment wins over the file
- Evidence: three runs (file only, environment over file, flag over environment) with their outputs.

## Assumptions

- Single-tenant installation with one shared bearer token, as in `secret-core`.
- The backend is reachable from `argocd-repo-server` over the cluster network; the plugin does not speak to Kubernetes to read secrets.
- Argo CD supports sidecar config-management plugins; the operator may patch `argocd-repo-server`.
- The plugin image bundles `helm` and `kustomize` at pinned versions matching the cluster's manifest expectations.
- References appear in YAML scalar values; keys are not scanned.
- The source directory is the application path; plain-YAML rendering is not recursive.
- The annotation key is `anchor-safe.github.io/project`; generic placeholders are resolved only inside documents that carry it.
- `split` indices are zero-based, matching the `custom.0` convention used by the referenced Passwork plugin.
- The annotation domain is provisional until the product organization owns a domain; renaming it later is a breaking change for every annotated resource.
- The CLI config file may contain the token; operators must protect it like a credential (mode `0600`, never committed).
- A render never needs more than 256 distinct references or a 1 MiB manifest body.
- Argo CD may cache rendered manifests in its own Redis; this is accepted for render-time resolution.

## Success Criteria

- SC-001 In the tested failure cases (missing reference, bad operation, wrong token, backend down), zero documents are emitted.
- SC-002 Render overhead stays under 300 ms p95 for 50 references on a local kind cluster, excluding the backend request.
- SC-003 A clean kind install plus a successful demo sync completes in under ten minutes, following the runbook.

## Edge Cases

- Reference with an empty project or field, or with uppercase or unsupported characters: rejected before the backend call.
- Duplicate references: resolved once, substituted everywhere.
- A string with several references: all are substituted in one pass.
- A value containing `|`, newlines or quotes: substituted verbatim and never re-parsed as YAML.
- A base64 string that decodes to text containing a reference but was not produced by `b64enc`: still substituted; this is documented behavior.
- Empty rendered input: exit successfully with empty output.
- A non-YAML document in the stream: the render fails rather than passing it through silently.
- More than 256 distinct references: rejected before the backend call.
- A backend `key_mismatch` or `corrupt` response: render fails with the backend's error code.

## Open Questions

- none

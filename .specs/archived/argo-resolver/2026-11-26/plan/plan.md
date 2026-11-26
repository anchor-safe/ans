# Anchor Safe: Argo CD Placeholder Resolution Plan

## Phase Contract

Inputs: `spec.md`, constitution, the archived `secret-core` contract. Outputs: `plan.md`, `contracts/resolve.md`. Stop if: spec intent cannot be implemented without inventing requirements — not the case.

## Goal

Add a render-time filter that turns `ans:<name>#<field>` references into values, ship it as an Argo CD config-management plugin, and package it in a single Helm chart. The same filter runs standalone outside Argo, and a resource annotated with its project may use the shorter `<field>` token. The filter is a thin client of the existing resolve API; the chart wires the backend, its storage and key, and the repo-server sidecar.

## MVP Slice

- `internal/resolve` + `ans resolve` against a stub backend, proven by tests: `AC-001`..`AC-009`, `AC-011`.
- Argo packaging and the chart follow once the filter is trustworthy.

## First Validation Path

```bash
go test -race ./internal/resolve/... ./cmd/ans/...
# fixture: rendered manifest with three references and one escaped literal
./bin/ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN" < fixture.yaml | diff - golden.yaml
# failure path must emit nothing and exit non-zero
./bin/ans resolve --backend http://127.0.0.1:8080 --token "$ANS_TOKEN" < broken.yaml > /dev/null; echo $?
```

## Scope

- Grammar, operations (including parameterized ones), annotation-scoped `<field>` tokens, escaping, YAML validation, base64-aware substitution, batching.
- Renderer auto-detection (local Helm, Kustomize, plain YAML) plus the `ans resolve`/`ans generate` subcommands, CMP config and sidecar image.
- Helm chart: backend Deployment, PVC, auto key Secret, Service, CMP ConfigMap, repo-server patch.
- kind end-to-end script and operator docs.
- Untouched: backend API, persistence, Raft, UI, authorization model.

## Performance Budget

- Filter overhead < 300 ms p95 for 50 references on kind, excluding the backend call (SC-002); peak memory < 64 MB for a 1 MiB manifest.
- Exactly one backend request per render; no per-placeholder calls (AC-009).

## Implementation Surfaces

- `internal/resolve` — new: scanner, grammar, op registry, base64-aware substitution, batch orchestration.
- `internal/generate` — new: source detection, local helm and kustomize invocation, plain-YAML concatenation.
- `cmd/ans/resolve.go`, `cmd/ans/generate.go`, `cmd/ans/config.go`, `cmd/ans/main.go` — new subcommands, shared config resolution and registration.
- `internal/client/client.go` — reuse `Resolve`; add a batch-size guard if needed.
- `deploy/plugin/plugin.yaml` — CMP definition and discovery glob.
- `deploy/plugin/Dockerfile` — sidecar image bundling `ans`, `helm`, `kustomize`.
- `deploy/helm/` — new chart: `Chart.yaml`, `values.yaml`, `templates/*` for backend, PVC, key Secret, Service, CMP ConfigMap, repo-server patch.
- `test/filter/` — integration tests with a stub backend.
- `test/e2e-kind/` — script and demo application.
- `README.md`, `docs/argo.md` — install and grammar.

## Bootstrapping Surfaces

- No chart, plugin config or sidecar image exists yet; all are new.
- `internal/resolve` has no predecessor; keep it free of Kubernetes imports so it can be unit-tested alone.
- The chart must not assume Raft; `raft-ha` will change the workload shape later.

## Architecture Impact

- Adds a second binary mode (`ans resolve`, `ans generate`) and a repo-server sidecar; no backend storage or contract change.
- Values now flow through Argo's renderer and cache; this is an accepted property of render-time resolution, documented in the operator guide.
- Chart owns a patch on `argocd-repo-server`; Argo upgrades can reset it, so re-applying the chart must be part of the upgrade runbook.

## Acceptance Approach

- AC-001 -> resolve filter unit test plus fixture: values placeholder becomes a scalar; surfaces `internal/resolve`.
- AC-002 -> `ans generate` on a directory without `Chart.yaml` or kustomization; sorted concatenation, no skipped files; surfaces `internal/generate`.
- AC-003 -> string with a reference inside a DSN; assert only the token changes.
- AC-004 -> table test for each op and left-to-right order; surfaces op registry.
- AC-005 -> unknown op returns an error, stdout empty; surfaces grammar.
- AC-006 -> stub backend returns 404 with `missing`; assert empty stdout and non-zero exit.
- AC-007 -> escaped token test; assert literal output.
- AC-008 -> base64 fixture; decode output and compare.
- AC-009 -> stub backend counts requests; one per invocation.
- AC-010 -> stub returns 401/connection refused; assert message and exit code.
- AC-011 -> capture stderr and logs during a successful render; no value present.
- AC-012 -> `test/e2e-kind` installs the chart, syncs the demo app, asserts `/readyz` and app health.
- AC-013 -> two apps, one with `ans.yaml`; assert only the marker app uses the plugin.
- AC-014 -> annotation fixture; generic tokens resolved in the document scope; the annotation survives in the output.
- AC-015 -> three-document fixture; annotated resolves, unannotated is byte-identical, escaped stays literal.
- AC-016 -> table test for `sha256sum`, `jsonParse|jsonPath`, `yamlPath` and `split(;).1` against fixed expectations.
- AC-017 -> table test for out-of-range index, empty separator, unbalanced argument and argument on a no-argument op; empty stdout.
- AC-018 -> config file, environment and flag precedence tests on a fixture; no Argo involved.

## Data and Contracts

- Data model: no change. The filter persists nothing; it only reads the backend and writes stdout.
- New contract `contracts/resolve.md`; the existing `POST /v1/resolve` is reused unchanged (all-or-nothing, 256 references, bearer).

## Implementation Strategy

- DEC-001 Config-management plugin sidecar instead of `helm.postRenderer`
  Why: it covers Helm, Kustomize and directory apps uniformly and receives `ARGOCD_APP_*` identity for audit.
  Tradeoff: patches `argocd-repo-server` and must be re-applied after Argo upgrades.
  Affects: `deploy/plugin`, `deploy/helm`, docs.
  Validation: AC-012, AC-013.

- DEC-002 Post-render substitution instead of pre-render value injection
  Why: one path for every source type; values with references survive into rendered output as strings, so no Helm flag replication.
  Tradeoff: `b64enc` hides references and requires DEC-004; typed values need `|int`/`|float`/`|bool`.
  Affects: `internal/resolve`.
  Validation: AC-001..AC-004.

- DEC-003 Validate-then-splice on raw bytes
  Why: preserves comments, quoting, anchors and block scalars exactly and never re-parses a substituted value.
  Tradeoff: a placeholder in a mapping key is rejected during the validation pass, and comments are not protected — acceptable; documents carrying the project annotation are still byte-spliced, with the annotation supplying the project for generic tokens, so their formatting is preserved too.
  Affects: `internal/resolve`.
  Validation: AC-003, AC-005.

- DEC-004 Base64-aware second pass
  Why: charts commonly encode before the plugin runs; without it the reference is invisible.
  Tradeoff: a legitimate base64 string that decodes to reference-shaped text would be substituted; the `ans:` magic makes this unlikely.
  Affects: `internal/resolve`.
  Validation: AC-008.

- DEC-005 One deduplicated batch request, fail-closed
  Why: satisfies AC-009, keeps audits readable, and inherits the backend's atomicity.
  Tradeoff: one bad reference fails the whole render; that is the intended behavior.
  Affects: `internal/resolve`, `internal/client`.
  Validation: AC-006, AC-009.

- DEC-006 Closed operation registry with left-to-right composition
  Why: a typo must fail, not silently change semantics; a fixed set is auditable.
  Tradeoff: adding an op requires a spec change; parameterized ops (`jsonPath(.a.b)`, `split(;).1`) force the parser to track parentheses and selectors.
  Affects: `internal/resolve`.
  Validation: AC-004, AC-005.

- DEC-007 Chart applies the repo-server patch behind a values flag
  Why: one install, no manual `kubectl patch`; keeps the marker-based opt-in.
  Tradeoff: the chart owns a third-party Deployment field; upgrades may reset it.
  Affects: `deploy/helm`, runbook.
  Validation: AC-012.

- DEC-008 Shared bearer token from a Secret, mounted into the sidecar
  Why: matches the single-tenant model of `secret-core`; no new identity system.
  Tradeoff: anyone who can read the sidecar env can read every value; accepted and documented.
  Affects: `deploy/helm`, `deploy/plugin`.
  Validation: AC-010, AC-012.

- DEC-009 Sidecar image bundles pinned `helm` and `kustomize`
  Why: the CMP must render charts itself; version drift would break charts silently.
  Tradeoff: image size grows and versions must be bumped deliberately.
  Affects: `deploy/plugin/Dockerfile`, chart values.
  Validation: AC-012.

- DEC-010 Marker-based discovery on `ans.yaml`
  Why: prevents the plugin from capturing applications that do not use Anchor Safe.
  Tradeoff: every participating repository needs one extra file.
  Affects: `deploy/plugin/plugin.yaml`, docs.
  Validation: AC-013.

- DEC-011 Renderer auto-detection with a plain-YAML fallback in `ans generate`
  Why: sources differ; a plain directory has no native renderer, and Kubernetes-only tooling still needs its documents emitted.
  Tradeoff: the plugin shells out to `helm`/`kustomize` and concatenates plain files; remote Helm repositories are deferred.
  Affects: `internal/generate`, `cmd/ans/generate.go`, `deploy/plugin`.
  Validation: AC-002, AC-012.

- DEC-012 Annotation-scoped generic placeholders
  Why: a resource with many fields should not repeat the project in every token; the annotation makes the shortcut explicit and local.
  Tradeoff: generic tokens are resolved in the same byte-splice pass, scoped by the annotation; non-matching `<...>` text is deliberately untouched.
  Affects: `internal/resolve`, `contracts/resolve.md`.
  Validation: AC-014, AC-015.

- DEC-013 One viper-based configuration resolver for every CLI command
  Why: CI and local runs need env or file configuration without repeating flags, and the precedence must match the backend's.
  Tradeoff: the CLI grows a config layer and must never print the token.
  Affects: `cmd/ans/config.go`, `cmd/ans/main.go`, `contracts/resolve.md`.
  Validation: AC-018.

## Incremental Delivery

### MVP (First Value)

- `internal/resolve` + `ans resolve` + stub-backend integration tests; no cluster needed.
- Covers AC-001..AC-009, AC-011, AC-014..AC-017; verified by the First Validation Path.

### Iterative Expansion

1. CMP `plugin.yaml` and sidecar image -> AC-013.
2. Helm chart (backend, PVC, key, Service, CMP, sidecar patch) -> AC-012.
3. kind e2e, operator docs, failure-path and log-leak hardening -> AC-010, AC-011, AC-012.

## Sequencing Notes

- Grammar and ops before batching: batching is worthless if tokenization is wrong.
- Filter before plugin: the CMP is a thin wrapper; chart before kind e2e, and the e2e must not encode behavior the chart does not provide.

## Risks

- Argo caches rendered manifests: values live in Redis and repo-server memory — document, isolate Argo, restrict repo-server access.
- The repo-server patch is lost on Argo upgrade — runbook re-apply step and an e2e sidecar assertion.
- The base64 heuristic could substitute an unexpected string — require the `ans:` prefix after decode and fuzz the decoder.
- Helm/Kustomize version skew breaks charts silently — pin versions in the sidecar image and expose them in `values.yaml`.
- A manifest with many references trips the backend cap — local 256-reference guard with a clear pre-call error.
- A repository without `ans.yaml` is not resolved — docs show the marker and `ans generate` reports it.

## Rollout and Compatibility

- New chart `0.1.0`, no migrations; the plugin name and discovery glob are a new contract, changes documented in `docs/argo.md`.
- No backend changes; `secret-core` remains compatible.

## Validation

- `go test -race ./internal/resolve/... ./cmd/ans/...` with table tests for grammar, ops, base64, escapes and failures.
- Stub-backend integration tests and golden-file diffs: batch count, 404/401/timeout mapping, empty stdout on failure.
- `test/e2e-kind`: install, sync, readiness, sidecar presence, leak scan of repo-server logs.
- Covers AC-001..AC-018 and DEC-001..DEC-013.

## Constitution Compliance

- No conflicts. The plugin holds no key (Single Decryption Boundary), fails closed, never logs values, and the chart keeps install to one Helm command. Render-time exposure to Argo is recorded in the spec context and accepted.

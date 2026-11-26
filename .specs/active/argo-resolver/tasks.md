# Anchor Safe: Argo CD Placeholder Resolution Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `contracts/resolve.md`.
Outputs: ordered tasks with `Touches:` and acceptance coverage.
Stop if: any AC cannot be mapped — not the case.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/resolve | T1.1, T1.2, T1.3, T1.4, T1.5 |
| internal/generate | T1.6 |
| cmd/ans | T2.1, T2.4, T2.5 |
| test/filter | T2.2, T2.3, T4.2 |
| deploy/plugin | T3.1, T3.2 |
| deploy/helm | T3.3, T3.4 |
| docs | T3.5, T4.3 |
| test/e2e-kind | T4.1, T4.2 |
| Makefile, README.md | T4.3 |

## Implementation Context

- MVP Goal: turn `ans:<name>#<field>[|op...]` in a rendered YAML stream into values via one backend call, failing closed.
- Acceptance Boundaries: `AC-001`..`AC-009`, `AC-011` first; packaging and e2e in Phase 3-4.
- Key Rules: ops `b64,url,json,int,float,bool,sha256sum,jsonParse,jsonPath(...),yamlPath(...),split(sep).N` applied left to right; unknown op, bad argument or out-of-range index is an error; `\ans:` and `\<` are literal; a token starting with `ans:` that does not match the grammar is an error; **stdout empty on any failure**; exactly one deduplicated backend call per invocation; 256-reference local cap.
- Generic `<field>` tokens resolve only inside a document annotated `anchor-safe.github.io/project`; non-matching `<...>` text is untouched and the annotation never leaks to sibling documents.
- Data/Domain Invariants: substitution is byte-splice on the original text, never a YAML re-encode; the annotation is detected per document and supplies the project for generic tokens in the same splice pass; a substituted value is never re-parsed; base64 strings that decode to text containing a reference are re-encoded; mapping keys must not contain references; `split` indices are zero-based.
- Contracts/Protocols: `contracts/resolve.md`; backend `POST /v1/resolve` is all-or-nothing with bearer auth; `404` carries `details.missing`; `401`, `5xx` and connection errors are render failures; CLI config precedence is flags > `ANS_*` env > `--config` file > defaults.
- Source detection (DEC-011): `Chart.yaml` -> `helm template`; kustomization file -> `kustomize build`; otherwise concatenate `*.yaml`/`*.yml` in sorted order. Remote Helm repositories are out of scope.
- Proof Signals: `go test -race ./internal/resolve/... ./cmd/ans/... ./test/filter/...`, golden-file diff, stub-backend request counter, `test/e2e-kind/run.sh` output.
- Out of Scope: replication, UI, per-app authorization, version pinning, caching between renders, generating secrets.

## Phase 1: Filter Core

Goal: make the resolver correct and testable without a cluster or a real backend.

- [x] T1.1 Implement scanning and grammar: find `ans:` tokens, parse project/field/ops, reject malformed tokens, and handle `\ans:` escapes. Touches: internal/resolve/parse.go, internal/resolve/parse_test.go
      Proof: code internal/resolve/parse.go scanText
      Proof: test internal/resolve/parse_test.go TestScanFindsReferencesAndEscapes
- [x] T1.2 Implement the closed operation registry and left-to-right composition for `b64`, `url`, `json`, `int`, `float`, `bool`. Touches: internal/resolve/ops.go, internal/resolve/ops_test.go
      Proof: code internal/resolve/ops.go Apply
      Proof: test internal/resolve/ops_test.go TestApplyTable
- [x] T1.3 Implement YAML stream validation (multi-document, key rejection) and byte-exact splicing that preserves quoting, comments and block scalars. Touches: internal/resolve/yaml.go, internal/resolve/yaml_test.go
      Proof: code internal/resolve/yaml.go splitDocuments
      Proof: test internal/resolve/yaml_test.go TestSplitDocumentsPreservesInput
- [x] T1.4 Implement the base64-aware pass: decode candidate strings, substitute references inside, re-encode. Touches: internal/resolve/base64.go, internal/resolve/base64_test.go
      Proof: code internal/resolve/base64.go applyBase64
      Proof: test internal/resolve/base64_test.go TestBase64AwareSubstitution
- [x] T1.5 Implement the orchestration: collect and dedupe references, enforce the 256 cap, call the backend once, apply values, and return typed errors with empty output on failure. Touches: internal/resolve/resolve.go, internal/resolve/resolve_test.go
      Proof: code internal/resolve/resolve.go Process
      Proof: test internal/resolve/resolve_test.go TestProcessMissingValueEmitsNothing
- [x] T1.6 Implement source detection and rendering: local chart when `Chart.yaml` exists, kustomize when a kustomization file exists, otherwise every `*.yaml`/`*.yml` in sorted order; emit one YAML stream. Touches: internal/generate/generate.go, internal/generate/generate_test.go
      Proof: code internal/generate/generate.go Detect
      Proof: test internal/generate/generate_test.go TestPlainRenderIsSortedAndSkipsMarker
- [x] T1.7 Implement annotation-scoped generic placeholders: detect `anchor-safe.github.io/project`, switch that document to node-walk substitution, resolve `<field>`/`<field|op>` tokens, handle `\<`, and leave non-matching `<...>` untouched. Touches: internal/resolve/annotations.go, internal/resolve/annotations_test.go
      Proof: code internal/resolve/annotations.go parseGeneric
      Proof: test internal/resolve/annotations_test.go TestGenericPlaceholderResolves
- [x] T1.8 Implement parameterized operations: `sha256sum`, `jsonParse`, `jsonPath(<expr>)`, `yamlPath(<expr>)` and `split(<sep>).<index>` with zero-based selection and hard errors on bad arguments. Touches: internal/resolve/ops.go, internal/resolve/ops_test.go
      Proof: code internal/resolve/ops.go applyOne
      Proof: test internal/resolve/ops_test.go TestApplyErrors

## Phase 2: MVP CLI

Goal: expose the filter as `ans resolve` and prove the error contract against a stub backend.

- [x] T2.1 Add the `ans resolve` subcommand: stdin to stdout, `--backend/--token/--token-file`, env defaults, exit codes 0/1/2, and diagnostics on stderr only. Touches: cmd/ans/resolve.go, cmd/ans/main.go, cmd/ans/resolve_test.go
      Proof: code cmd/ans/resolve.go newResolveCommand
      Proof: test cmd/ans/resolve_test.go TestResolveCommandEndToEnd
- [x] T2.2 Add stub-backend integration tests: request count, 404 with `missing`, 401, connection refused, invalid operation argument or index, and empty stdout on every failure. Touches: test/filter/filter_test.go
      Proof: test test/filter/filter_test.go TestOneCallForManyReferences
- [x] T2.3 Add golden fixtures for a realistic Helm-style manifest covering values, plain fields, an embedded DSN, an escape, a b64enc chart, an annotated resource with generic tokens, and the extended operations. Touches: test/filter/golden_test.go, test/filter/testdata/
      Proof: test test/filter/golden_test.go TestGolden
- [x] T2.4 Add the `ans generate` subcommand used by the CMP: run source detection, pipe the rendered stream through the filter, and report the detected kind on stderr. Touches: cmd/ans/generate.go, cmd/ans/generate_test.go, cmd/ans/main.go
      Proof: code cmd/ans/generate.go newGenerateCommand
      Proof: test cmd/ans/generate_test.go TestGenerateCommandPlainSource
- [x] T2.5 Add shared CLI configuration: `--config`, `ANS_*` environment and file resolution with flags > env > file > defaults, used by every command, token never printed. Touches: cmd/ans/config.go, cmd/ans/config_test.go, cmd/ans/main.go
      Proof: code cmd/ans/config.go resolve
      Proof: test cmd/ans/config_test.go TestEnvironmentBeatsConfigFile

## Phase 3: Packaging

Goal: install the plugin with one Helm command and document it.

- [x] T3.1 Write the CMP definition: plugin name `ans`, `discover.find.glob` on `**/ans.yaml`, and a generate command that invokes `ans generate`. Touches: deploy/plugin/plugin.yaml
      Proof: chore deploy/plugin/plugin.yaml
- [x] T3.2 Build the sidecar image bundling `ans`, `helm` and `kustomize` at pinned versions, non-root. Touches: deploy/plugin/Dockerfile, deploy/plugin/versions.env
      Proof: chore deploy/plugin/Dockerfile
      Proof: chore deploy/plugin/versions.env
- [x] T3.3 Add the backend half of the chart: Deployment, PVC, Service, auto-generated key volume, token Secret, readiness probes, resource limits. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/templates/backend-deployment.yaml, deploy/helm/templates/backend-service.yaml, deploy/helm/templates/backend-pvc.yaml, deploy/helm/templates/backend-key-pvc.yaml, deploy/helm/templates/token-secret.yaml, deploy/helm/templates/_helpers.tpl
      Proof: code deploy/helm/Chart.yaml
      Proof: code deploy/helm/templates/backend-deployment.yaml
- [x] T3.4 Add the Argo half of the chart: CMP ConfigMap and the `argocd-repo-server` sidecar patch behind `argocd.enabled`. Touches: deploy/helm/templates/cmp-configmap.yaml, deploy/helm/templates/repo-server-patch.yaml, deploy/helm/templates/NOTES.txt
      Proof: code deploy/helm/templates/cmp-configmap.yaml
      Proof: code deploy/helm/templates/repo-server-patch.yaml
- [x] T3.5 Document install, grammar, failure modes and the Argo-upgrade re-patch step. Touches: docs/argo.md, README.md
      Proof: docs docs/argo.md
      Proof: docs README.md

## Phase 4: Validation

Goal: prove the packaged path in a cluster and leave the runbook accurate.

- [x] T4.1 Add the kind e2e: install the chart with Argo integration, sync a demo app with `ans.yaml`, assert readiness, sidecar presence and application health. Touches: test/e2e-kind/run.sh, test/e2e-kind/demo/
      Proof: test test/e2e-kind/run.sh
- [x] T4.2 Assert marker-only activation and no values in repo-server or plugin logs during the e2e. Touches: test/e2e-kind/run.sh, test/filter/marker_test.go
      Proof: test test/filter/marker_test.go TestPluginDiscoveryIsMarkerScoped
- [x] T4.3 Run `make verify`, update the runbook with the Argo section and sidecar re-patch procedure. Touches: Makefile, docs/runbook.md
      Proof: chore Makefile
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.3, T1.5, T2.2, T3.3, T4.1
- AC-002 -> T1.3, T1.5, T1.6, T2.3, T2.4
- AC-003 -> T1.3, T2.3
- AC-004 -> T1.2, T2.2, T2.3
- AC-005 -> T1.1, T1.2, T2.2
- AC-006 -> T1.5, T2.2
- AC-007 -> T1.1, T2.3
- AC-008 -> T1.4, T2.3
- AC-009 -> T1.5, T2.2
- AC-010 -> T1.5, T2.2
- AC-011 -> T2.1, T4.2
- AC-012 -> T3.3, T3.4, T4.1
- AC-013 -> T3.1, T4.2
- AC-014 -> T1.7, T2.3
- AC-015 -> T1.7, T2.3
- AC-016 -> T1.8, T2.3
- AC-017 -> T1.8, T2.2
- AC-018 -> T2.5, T2.1

## Notes

- Phase 1 has no Kubernetes or Argo dependency; it must stay importable and unit-testable on its own.
- The backend is not modified by this feature; if a task seems to need a new endpoint or field, stop and return to spec.
- `test/e2e-kind` is a manual script (not CI) because it needs a cluster with Argo CD installed.

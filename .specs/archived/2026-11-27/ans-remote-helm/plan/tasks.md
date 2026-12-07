# Remote Helm Charts with Pre-Render Values Tasks

## Phase Contract

Inputs: `.specs/active/ans-remote-helm/spec.md` and the existing `ans generate`/CMP surfaces.
Outputs: ordered executable tasks with acceptance coverage.
Stop if: a task has no observable outcome or an AC cannot be mapped.

## Surface Map

| Surface | Tasks |
|---------|-------|
| cmd/ans/generate.go | T1.1, T2.1, T2.2 |
| internal/generate/generate.go | T1.2, T2.2 |
| internal/generate/credentials.go | T1.3 |
| internal/generate/generate_test.go | T3.1 |
| internal/generate/credentials_test.go | T3.1, T3.3 |
| cmd/ans/generate_test.go | T3.2, T3.3 |
| deploy/helm/values.yaml | T4.1 |
| deploy/helm/templates/repo-server-patch.yaml | T4.1 |
| docs/argo.md | T4.2 |
| docs/runbook.md | T4.2 |
| Makefile | T4.3 |

## Implementation Context

- MVP Goal: render one app from a private remote Helm chart with pre-render values and configured credentials.
- Acceptance Boundaries: AC-001, AC-002, AC-003, AC-004.
- Key Rules: fail closed on any Helm/backend/credential error; never log secret values; preserve local Helm/Kustomize/plain behavior; no hardcoded Secret key names.
- Data/Domain Invariants: only ans-backend holds keys; plaintext never reaches git, logs, audit, or persistent storage; temp values files are `0600` and removed.
- Contracts/Protocols: existing `ans generate` CLI/CMP contract, `HELM_*` plugin env names, Helm CLI flags.
- Proof Signals: unit tests with fake Helm, transformation tests, chart values/patch, migration docs, full gates.
- Out of Scope: OCI charts, passwork data export automation, inline `HELM_VALUES`/`HELM_SETTINGS`, API/schema/UI/audit changes.
- DEC-001: use `helm template --repo`; do not add `repo add`/`pull`/`untar`.
- DEC-002: resolve values before Helm; one file via stdin (`-f -`), multiple via `0600` temp files.
- DEC-003: credentials come from a mounted Secret with configurable file names/type; passwork env names stay accepted during migration.
- DEC-004: `<pap:...>` is not treated as an ans reference; migration is explicit.
- DEC-005: keep post-render resolution for references outside values.
- DEC-006: no `<pap:...>` alias and no inline/settings support unless the open questions confirm usage.
- DEC-007: do not implement an Argo Helm post-renderer; Argo CD does not support one.

## Phase 1: Foundation

Goal: make the remote Helm path and credential resolver explicit without changing local rendering.

- [x] T1.1 Parse remote Helm env (`HELM_REPO_URL`, `HELM_CHART_NAME`, `HELM_CHART_VERSION`, optional release) and select remote mode only when the repo URL is set; keep local mode unchanged. Touches: cmd/ans/generate.go
      Proof: code cmd/ans/generate.go remoteOptions
- [x] T1.2 Add `generate.RenderRemote` that runs `helm template <release> <chart> --repo <url>` with optional `--version`, namespace, CRDs, and values files; return Helm errors without stdout. Touches: internal/generate/generate.go
      Proof: code internal/generate/generate.go RenderRemote
- [x] T1.3 Add a credential resolver over a configured directory: explicit file names, `<TYPE>_HELM_USERNAME`/`_PASSWORD`, defaults `username`/`password`, single-pair detection, ambiguity/missing-file errors, and TLS file names. Touches: internal/generate/credentials.go
      Proof: code internal/generate/credentials.go ResolveCredentials

## Phase 2: MVP Slice

Goal: deliver the value-preserving render path end to end.

- [x] T2.1 Pre-render values: read `HELM_VALUES_FILES` or fall back to `values.yaml`, resolve references in memory, pass one file via stdin and multiple files via ordered `0600` temp files with unconditional cleanup. Touches: cmd/ans/generate.go
      Proof: code cmd/ans/generate.go prepareValues
- [x] T2.2 Wire the flow: values pre-render → local or remote Helm → post-render resolve; keep Kustomize/plain paths and existing error/exit behavior intact. Touches: cmd/ans/generate.go, internal/generate/generate.go
      Proof: code cmd/ans/generate.go RunE

## Phase 3: Core Implementation

Goal: prove private-repo rendering, transformations, and failure boundaries.

- [x] T3.1 Add fake-Helm unit tests for `--repo`, chart/version, namespace, CRDs, `--username`/`--password`, TLS flags, and credential resolution precedence. Touches: internal/generate/generate_test.go, internal/generate/credentials_test.go
      Proof: test internal/generate/generate_test.go TestRenderRemoteBuildsHelmCommand
- [x] T3.2 Add tests proving values are resolved before chart `b64enc`/`sha256sum`/`quote` and that post-render references still resolve. Touches: cmd/ans/generate_test.go
      Proof: test cmd/ans/generate_test.go TestGenerateHelmPreResolvesValues
- [x] T3.3 Add tests for one-vs-multiple values handling, temp-file cleanup, missing/ambiguous credentials, fail-closed backend/Helm errors, and no secret values in logs. Touches: cmd/ans/generate_test.go, internal/generate/credentials_test.go
      Proof: test cmd/ans/generate_test.go TestGenerateHelmMultipleValuesCleanup

## Phase 4: Validation

Goal: make the feature deployable and migrate one app safely.

- [x] T4.1 Extend the chart values and repo-server patch for configurable Secret name, mount path, credential file names/type, TLS flags, and a writable Helm home; omit credentials when no Secret is configured. Touches: deploy/helm/values.yaml, deploy/helm/templates/repo-server-patch.yaml
      Proof: code deploy/helm/templates/repo-server-patch.yaml
- [x] T4.2 Document remote mode, pre-render values, configurable credentials, passwork env compatibility, `<pap:...>` → `<ans:...>` migration, and cutover/rollback. Touches: docs/argo.md, docs/runbook.md
      Proof: docs docs/argo.md
- [x] T4.3 Add a focused `make test-cmp` target and run `go test -race ./...`, `go vet ./...`, `helm lint`, and the new tests before handoff. Touches: Makefile
      Proof: chore Makefile

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.3, T2.2, T3.1, T4.3
- AC-002 -> T2.1, T2.2, T3.2, T4.3
- AC-003 -> T2.2, T3.2
- AC-004 -> T1.3, T3.1, T4.1
- AC-005 -> T2.1, T3.3
- AC-006 -> T3.3, T4.2, T4.3

## Notes

- Add `Proof:` under each task when marking it `[x]`; completion without proof is blocked by `speckeep check`.
- Keep the one-values-file path free of temp files; the multiple-file path exists for parity and edge cases.
- Re-check the open questions in `spec.md` before implementing inline values or OCI support.

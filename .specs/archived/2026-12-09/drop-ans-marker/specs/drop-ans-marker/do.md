# Drop the mandatory ans.yaml discovery marker

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/plugin/module-context/context.md, deploy/helm/module-context/context.md, test/module-context/context.md
Baseline: worktree:808d842052b4d4c7

## Goal

Make ans opt-in per Application with `plugin.name: ans` instead of requiring an
empty `ans.yaml` in every source directory. Argo CD skips discovery when the CMP
does not configure it, so an explicit plugin name is enough; this fits
app-of-apps and Helm-generated Applications.
Out: no backend, resolver or Raft changes; no automatic fallback to the plugin.

## Acceptance Criteria

- AC-001 Given the standalone CMP manifest and the Helm chart, When they render, Then neither configures `discover`, and `generate` still runs `ans generate`.
- AC-002 Given a source without `ans.yaml`, When the Application sets `plugin.name: ans`, Then ans renders it; without `plugin.name`, Argo CD uses native detection, and a leftover `ans.yaml` in a plain source is still skipped.
- AC-003 Given the docs, demo and release metadata, When reviewed, Then every example selects the plugin by name, no step requires `ans.yaml`, and chart/app/plugin/image tags are 0.5.0 with all checks passing.

## Scope

- In: `deploy/plugin/plugin.yaml`, `deploy/helm/templates/cmp-configmap.yaml`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `docs/runbook.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/e2e-kind/demo/README.md`, `test/filter/discovery_test.go`, `test/helm/no-discovery.sh`, `test/helm/plugin-token-bootstrap.sh`, `test/helm/versions.sh`, `test/helm/subpath.sh`, `deploy/plugin/module-context/context.md`, `deploy/helm/module-context/context.md`, `deploy/plugin/module-context/changelog/2026-12-09-105301-drop-ans-marker.md`, `deploy/helm/module-context/changelog/2026-12-09-105301-drop-ans-marker.md`, `test/module-context/changelog/2026-12-09-105301-drop-ans-marker.md`, `.speckeep/changelog/2026-12-09-105301-drop-ans-marker.md`
- Out: backend, API, resolver grammar, Raft, refresh logic.

## Tasks

- [x] T1.1 Remove the discovery block from the standalone CMP manifest. Touches: deploy/plugin/plugin.yaml
      Proof: code deploy/plugin/plugin.yaml
- [x] T1.2 Remove the discovery block from the chart CMP ConfigMap. Touches: deploy/helm/templates/cmp-configmap.yaml
      Proof: code deploy/helm/templates/cmp-configmap.yaml
- [x] T1.3 Set `plugin.name: ans` in the e2e Application, delete the demo marker and update the demo README. Touches: test/e2e-kind/run.sh, test/e2e-kind/demo/README.md
      Proof: code test/e2e-kind/run.sh
- [x] T1.4 Replace the marker-scoped test with a no-discovery contract test (rename `marker_test.go`). Touches: test/filter/discovery_test.go
      Proof: test test/filter/discovery_test.go TestPluginHasNoDiscovery
- [x] T1.5 Assert in a Helm render that the CMP ConfigMap has no discovery and keeps the generate command. Touches: test/helm/no-discovery.sh
      Proof: test test/helm/no-discovery.sh no discovery render OK
- [x] T1.6 Rewrite install, smoke and refresh docs to select the plugin by name and rename the CLI config example. Touches: docs/argo.md, docs/runbook.md, README.md, test/e2e-kind/demo/README.md
      Proof: docs docs/argo.md
- [x] T1.7 Move chart/app/plugin and image tags plus release examples to 0.5.0. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.8 Record the contract change in module contexts and changelogs. Touches: deploy/plugin/module-context/context.md, deploy/helm/module-context/context.md, deploy/plugin/module-context/changelog/2026-12-09-105301-drop-ans-marker.md, deploy/helm/module-context/changelog/2026-12-09-105301-drop-ans-marker.md, test/module-context/changelog/2026-12-09-105301-drop-ans-marker.md, .speckeep/changelog/2026-12-09-105301-drop-ans-marker.md
      Proof: docs deploy/plugin/module-context/context.md
- [x] T1.9 Run the chart version gate, lint and render scripts. Touches: test/helm/no-discovery.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.10 Run the plugin, generate and CLI Go tests. Touches: test/filter/discovery_test.go
      Proof: command exit=0 go test ./test/filter ./internal/generate ./cmd/ans

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.5
- AC-002 -> T1.3, T1.4, T1.10
- AC-003 -> T1.6, T1.7, T1.9

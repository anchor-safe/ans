# Prepare the 0.4.0 release metadata

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md, deploy/plugin/module-context/context.md, test/module-context/context.md
Baseline: worktree:2fb69d35ec8826e5

## Goal

Move every release-version reference from 0.3.0 to 0.4.0 so the tag/version
gate accepts `v0.4.0` and operators copy the right commands. No runtime behavior
changes.
Out: no features, chart behavior, image builds, tags or commits.

## Acceptance Criteria

- AC-001 Given the tree, When the release workflow's version gate runs, Then `Chart.yaml` `version`/`appVersion` and `versions.env` `ANS_VERSION` are all `0.4.0`.
- AC-002 Given default values, When the chart renders, Then backend and plugin image tags are `0.4.0`.
- AC-003 Given docs and kind/e2e defaults, When a reader copies a command or runs a script, Then they reference `0.4.0`, not `0.3.0`.
- AC-004 Given the chart checks, When lint/render/tests run, Then they pass and no unrelated behavior changes.

## Scope

- In: `deploy/helm`, `deploy/plugin`, `docs`, `README.md`, `test/helm`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/module-context/changelog/2026-12-08-211920-ans-release-0.4.0.md`
- Out: source code, chart behavior, image contents, old changelog fragments, tags.

## Tasks

- [x] T1.1 Set chart `version`/`appVersion` and both `values.yaml` image tags to 0.4.0. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml
      Proof: code deploy/helm/values.yaml
- [x] T1.2 Set the plugin release version to 0.4.0. Touches: deploy/plugin/versions.env
      Proof: code deploy/plugin/versions.env
- [x] T1.3 Update install/build/release examples and version references. Touches: README.md, docs/argo.md, docs/raft.md, docs/release.md
      Proof: docs docs/release.md
- [x] T1.4 Update test defaults and the rendered chart-version assertion. Touches: test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: test test/helm/plugin-token-bootstrap.sh
- [x] T1.5 Verify version consistency, chart lint/render and helm test scripts. Touches: deploy/helm/Chart.yaml, deploy/plugin/versions.env, test/helm/versions.sh, test/helm/
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.6 Write changelog fragments for the touched modules. — Touches: deploy/helm/module-context/changelog/2026-12-08-211920-ans-release-0.4.0.md, deploy/plugin/module-context/changelog/2026-12-08-211920-ans-release-0.4.0.md, test/module-context/changelog/2026-12-08-211920-ans-release-0.4.0.md
      Proof: docs deploy/helm/module-context/changelog/2026-12-08-211920-ans-release-0.4.0.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.5
- AC-002 -> T1.1, T1.5
- AC-003 -> T1.3, T1.4
- AC-004 -> T1.5

# Release 0.4.1 with the base-path Raft probe fix

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md
Baseline: worktree:7af9bd594b9f8888

## Goal

Ship 0.4.1 with the Raft probe fix: a fresh `basePath: /ans` install must
bootstrap, and every release reference must point at 0.4.1.
Out: no new features or runtime behavior beyond the probe URL fix.

## Acceptance Criteria

- AC-001 Given `basePath: /ans`, When the StatefulSet renders, Then every `--raft-probe-urls` entry ends with `/ans`.
- AC-002 Given an empty base path, When the StatefulSet renders, Then the probe URLs are unchanged.
- AC-003 Given the release metadata, When the tag gate runs, Then chart/app/plugin/image tags are all 0.4.1.
- AC-004 Given a fresh `/ans` install, When the three pods start, Then the voters bootstrap and a leader appears.
- AC-005 Given the chart checks, When the package is complete, Then lint/render/subpath/plugin-token tests pass.

## Scope

- In: `deploy/helm/templates/_raft.tpl`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/helm/plugin-token-bootstrap.sh`, `test/helm/subpath.sh`, `test/helm/versions.sh`, `deploy/helm/module-context/context.md`, `deploy/helm/module-context/changelog/2026-12-09-010647-raft-probe-basepath.md`, `test/module-context/changelog/2026-12-09-010647-raft-probe-basepath.md`, `deploy/plugin/module-context/changelog/2026-12-09-013500-release-0.4.1.md`
- Out: backend code, new features, Raft algorithm changes.

## Tasks

- [x] T1.1 Append the configured base path to every Raft probe URL. Touches: deploy/helm/templates/_raft.tpl
      Proof: code deploy/helm/templates/_raft.tpl
- [x] T1.2 Move chart/app/plugin and image tags to 0.4.1. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env
      Proof: code deploy/helm/values.yaml
- [x] T1.3 Update release examples, docs and e2e/test defaults to 0.4.1. Touches: README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: docs docs/release.md
- [x] T1.4 Assert the `/ans` probe URL in the subpath render test. Touches: test/helm/subpath.sh
      Proof: test test/helm/subpath.sh subpath render OK
- [x] T1.5 Run the version gate, Helm lint/render and chart test scripts. Touches: deploy/helm/Chart.yaml, deploy/plugin/versions.env, test/helm/versions.sh, test/helm/subpath.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.6 Record the fix and release in the changelogs and chart context. Touches: deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/2026-12-09-010647-raft-probe-basepath.md, test/module-context/changelog/2026-12-09-010647-raft-probe-basepath.md, deploy/plugin/module-context/changelog/2026-12-09-013500-release-0.4.1.md
      Proof: docs deploy/helm/module-context/changelog/2026-12-09-010647-raft-probe-basepath.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.4
- AC-002 -> T1.1, T1.4
- AC-003 -> T1.2, T1.3, T1.5
- AC-004 -> T1.1, T1.5
- AC-005 -> T1.4, T1.5

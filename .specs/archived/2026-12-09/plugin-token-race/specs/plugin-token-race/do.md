# Keep the plugin token through transient bootstrap failures

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md
Baseline: worktree:2755961a78f4dc34

## Goal

Stop the plugin-token bootstrap Job from rotating a working token when the
backend is briefly unavailable during a chart upgrade, and ship the fix as
0.5.2 with a test for the keep/rotate/transient decisions.
Out: no change to the token format, identity API or repo-server patch contract.

## Acceptance Criteria

- AC-001 Given the existing plugin token validates with 200, When the Job runs, Then it keeps the token and only refreshes the identity fields.
- AC-002 Given the backend returns 401, When the Job runs, Then it rotates the token; given a transient 5xx, connection error or timeout, When retries are exhausted, Then it fails without rewriting the Secret.
- AC-003 Given the release metadata, When the version gate and chart checks run, Then chart, app, plugin and image tags are 0.5.2 and the docs/notes agree.

## Scope

- In: `deploy/helm/files/plugin-token-bootstrap.sh`, `deploy/helm/templates/plugin-token-bootstrap.yaml`, `test/helm/plugin-token-bootstrap-token.sh`, `test/helm/plugin-token-bootstrap.sh`, `test/helm/subpath.sh`, `deploy/helm/module-context/context.md`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `deploy/helm/module-context/changelog/2026-12-09-130752-release-0.5.2.md`, `deploy/plugin/module-context/changelog/2026-12-09-130752-release-0.5.2.md`, `test/module-context/changelog/2026-12-09-130752-release-0.5.2.md`, `.speckeep/changelog/2026-12-09-130752-release-0.5.2.md`
- Out: the ans API, identity schema, Raft, and the repo-server patch.

## Tasks

- [x] T1.1 Extract the bootstrap script and rotate only on a definite 401; retry transient validation failures. Touches: deploy/helm/files/plugin-token-bootstrap.sh, deploy/helm/templates/plugin-token-bootstrap.yaml
      Proof: code deploy/helm/files/plugin-token-bootstrap.sh
- [x] T1.2 Add a behavior test for keep, rotate and transient decisions. Touches: test/helm/plugin-token-bootstrap-token.sh
      Proof: test test/helm/plugin-token-bootstrap-token.sh plugin-token decisions OK
- [x] T1.3 Assert the retry guard in the rendered Job and document the contract. Touches: test/helm/plugin-token-bootstrap.sh, test/helm/subpath.sh, deploy/helm/module-context/context.md
      Proof: test test/helm/plugin-token-bootstrap.sh plugin-token-bootstrap render OK
- [x] T1.4 Move chart/app/plugin and image tags to 0.5.2. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.5 Record the release in module changelogs. Touches: deploy/helm/module-context/changelog/2026-12-09-130752-release-0.5.2.md, deploy/plugin/module-context/changelog/2026-12-09-130752-release-0.5.2.md, test/module-context/changelog/2026-12-09-130752-release-0.5.2.md, .speckeep/changelog/2026-12-09-130752-release-0.5.2.md
      Proof: docs deploy/helm/module-context/changelog/2026-12-09-130752-release-0.5.2.md
- [x] T1.6 Run the token decision test, version gate and chart checks. Touches: test/helm/plugin-token-bootstrap-token.sh
      Proof: command exit=0 test/helm/plugin-token-bootstrap-token.sh

## Acceptance Coverage

- AC-001 -> T1.1, T1.2
- AC-002 -> T1.1, T1.2, T1.3
- AC-003 -> T1.4, T1.5, T1.6

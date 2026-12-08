# Bootstrap a scoped ans plugin token

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md, internal/api/module-context/context.md
Baseline: worktree:3b268a8c463f126e

## Goal

The chart can optionally create a scoped ans identity and Secret for the `ans-plugin` sidecar, so the repo-server no longer receives the backend root token. The chart also bumps to 0.2.0 for the new capability.

Out: bootstrapping the Argo CD API token, automatic repo-server patching, and changing the backend identity/authorization contract.

## Acceptance Criteria

- AC-001 Given `argocd.pluginToken.bootstrap=true` When the chart renders Then it creates a ServiceAccount/Role/RoleBinding and a post-install/post-upgrade Job that waits for backend readiness, creates or rotates the named identity with `can_register_apps` and viewer access, and writes `<fullname>-plugin-token`.
- AC-002 Given the same values When `repo-server-patch.yaml` renders Then `ANS_TOKEN` reads the plugin Secret, not `<fullname>-token`.
- AC-003 Given `bootstrap=false` When the chart renders Then no bootstrap Job/RBAC exists and the repo-server patch keeps the root token (current behavior).
- AC-004 The bootstrap path never puts the token in values, logs or rendered ConfigMaps; the Job is idempotent and validates an existing token via `/v1/me`.
- AC-005 Chart/version metadata is 0.2.0 and the release workflow inputs stay consistent.

## Scope

- In: `deploy/helm`, `deploy/plugin/versions.env`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `README.md`, `test/e2e-kind`, `test/helm`, module context/changelog.
- Out: Argo CD account/token bootstrap, auto-patching third-party Deployments, backend code changes.

## Tasks

- [x] T1.1 Add `argocd.pluginToken` values, the bootstrap ServiceAccount/Role/RoleBinding and the post-install/post-upgrade Job; use the configured Secret when bootstrap is enabled. Touches: deploy/helm/values.yaml, deploy/helm/templates/plugin-token-bootstrap.yaml, deploy/helm/templates/plugin-token-rbac.yaml
      Proof: code deploy/helm/templates/plugin-token-bootstrap.yaml
- [x] T1.2 Point the repo-server patch at the plugin Secret when bootstrap is enabled and document the apply order/rotation behavior. Touches: deploy/helm/templates/repo-server-patch.yaml, deploy/helm/templates/NOTES.txt, docs/argo.md
      Proof: docs docs/argo.md
- [x] T1.3 Bump chart/app/plugin version to 0.2.0 and update image tags. — Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/release.md, README.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh
      Proof: code deploy/helm/Chart.yaml
- [x] T1.4 Render with bootstrap on/off and assert the Job, RBAC, Secret reference and version. — Touches: deploy/helm/templates/plugin-token-bootstrap.yaml, deploy/helm/templates/repo-server-patch.yaml, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/plugin-token-bootstrap.sh
- [x] T1.5 Update the Helm module context and add a changelog fragment. Touches: deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/
      Proof: docs deploy/helm/module-context/context.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.4
- AC-002 -> T1.2, T1.4
- AC-003 -> T1.1, T1.4
- AC-004 -> T1.1, T1.2
- AC-005 -> T1.3, T1.4

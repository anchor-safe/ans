# Make the one-time identity token impossible to miss

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md
Baseline: worktree:9faca5df42b55011

## Goal

Show a newly created or rotated identity token in a non-dismissible dialog, and
make the "New token" path explicit for existing identities. Tokens stay
hash-only, so an old token can never be revealed again.
Out: storing plaintext tokens or adding a token-retrieval API.

## Acceptance Criteria

- AC-001 Given a create or rotate response with a token, When the UI receives it, Then a modal shows the token with Copy and "I stored it"; backdrop, Escape and the header X cannot dismiss it.
- AC-002 Given an existing identity, When the user needs a token, Then the key action is labelled as issuing a new token, shows the replacement after confirmation, and the page explains that old tokens are never shown again.
- AC-003 Given a binding row, When the user types in the project or secret field, Then existing names are suggested and filterable, secrets follow the selected project, and free text still works.
- AC-004 Given 0.5.4 metadata, When the UI tests/build, version gate and chart checks run, Then they pass.

## Scope

- In: `ui/src/components/ui.tsx`, `ui/src/components/TokenDialog.tsx`, `ui/src/components/TokenPanel.tsx`, `ui/src/components/TokenDialog.test.ts`, `ui/src/pages/Access.test.ts`, `ui/src/components/RequireAdmin.tsx`, `ui/src/components/RequireAdmin.test.ts`, `ui/src/pages/Access.tsx`, `ui/module-context/context.md`, `ui/module-context/changelog/2026-12-09-144404-token-visibility.md`, `docs/auth.md`, `docs/ui.md`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/helm/plugin-token-bootstrap.sh`, `deploy/helm/module-context/changelog/2026-12-09-144404-release-0.5.4.md`, `deploy/plugin/module-context/changelog/2026-12-09-144404-release-0.5.4.md`, `test/module-context/changelog/2026-12-09-144404-release-0.5.4.md`, `.speckeep/changelog/2026-12-09-144404-release-0.5.4.md`
- Out: backend/API changes, token hashing, retrieval of old tokens.

## Tasks

- [x] T1.1 Add a dismissible option to the dialog primitive. Touches: ui/src/components/ui.tsx
      Proof: code ui/src/components/ui.tsx
- [x] T1.2 Replace the token banner with a non-dismissible token dialog. Touches: ui/src/components/TokenDialog.tsx, ui/src/components/TokenPanel.tsx
      Proof: code ui/src/components/TokenDialog.tsx
- [x] T1.3 Wire the dialog into Access and explain the New token path. Touches: ui/src/pages/Access.tsx, ui/src/pages/Access.test.ts
      Proof: code ui/src/pages/Access.tsx
- [x] T1.4 Test that the token renders and the dialog requires acknowledgement. Touches: ui/src/components/TokenDialog.test.ts
      Proof: test ui/src/components/TokenDialog.test.ts TokenDialog
- [x] T1.5 Document the one-time token and no-retrieval contract. Touches: ui/module-context/context.md, docs/auth.md, docs/ui.md
      Proof: docs docs/ui.md
- [x] T1.6 Move chart/app/plugin and image tags to 0.5.4. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.7 Record the release in changelogs. Touches: ui/module-context/changelog/2026-12-09-144404-token-visibility.md, deploy/helm/module-context/changelog/2026-12-09-144404-release-0.5.4.md, deploy/plugin/module-context/changelog/2026-12-09-144404-release-0.5.4.md, test/module-context/changelog/2026-12-09-144404-release-0.5.4.md, .speckeep/changelog/2026-12-09-144404-release-0.5.4.md
      Proof: docs ui/module-context/changelog/2026-12-09-144404-token-visibility.md
- [x] T1.8 Run the UI tests/build, version gate and chart checks. Touches: ui/src/components/TokenDialog.test.ts
      Proof: command exit=0 npm --prefix ui test
- [x] T1.9 Add searchable project and secret suggestions to binding rows. Touches: ui/src/pages/Access.tsx
      Proof: code ui/src/pages/Access.tsx
- [x] T1.10 Keep admin pages mounted while /v1/me refreshes. Touches: ui/src/components/RequireAdmin.tsx
      Proof: code ui/src/components/RequireAdmin.tsx
- [x] T1.11 Test that the admin gate keeps children mounted. Touches: ui/src/components/RequireAdmin.test.ts
      Proof: test ui/src/components/RequireAdmin.test.ts RequireAdmin

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.4, T1.10, T1.11
- AC-002 -> T1.3, T1.5
- AC-003 -> T1.9
- AC-004 -> T1.6, T1.7, T1.8

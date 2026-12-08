# Docs for base path, public packages and bootstrap access

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/helm/module-context/context.md
Baseline: worktree:855d6dd5a04e8427

## Goal

Land the documentation that was parked in the stash and still describes missing
operator knowledge: the base path in Helm NOTES, public GHCR packages, the
bootstrap token/UI login and plugin verification.
Out: no code, chart behavior or API change.

## Acceptance Criteria

- AC-001 Given `basePath: /ans`, When Helm renders NOTES, Then the backend and CLI URLs end with `/ans`.
- AC-002 Given the docs, When an operator reads them, Then auth covers the root bootstrap token and UI login, Argo covers plugin verification, and release/raft cover public GHCR packages.
- AC-003 Given the docs-only change, When checks run, Then `helm lint`, `helm template` and `git diff --check` pass; no Go/UI behavior changes.
- AC-004 Given the repository, When the change lands, Then the stash is gone and its useful content is in Git rather than a hidden stash entry.

## Scope

- In: `deploy/helm/templates/NOTES.txt`, `docs/argo.md`, `docs/auth.md`, `docs/raft.md`, `docs/release.md`, `docs/runbook.md`, `deploy/helm/module-context/changelog/2026-12-08-181522-docs-access-notes.md`
- Out: source, chart templates other than NOTES, release version, cluster changes.

## Tasks

- [x] T1.1 Make the Helm NOTES backend/CLI URLs include the configured base path and verify the rendered output. Touches: deploy/helm/templates/NOTES.txt
      Proof: code deploy/helm/templates/NOTES.txt
- [x] T1.2 Land the public-package, bootstrap-access and plugin-verification documentation. Touches: docs/argo.md, docs/auth.md, docs/raft.md, docs/release.md, docs/runbook.md
      Proof: docs docs/auth.md
- [x] T1.3 Run Helm lint/render and whitespace checks. Touches: deploy/helm/templates/NOTES.txt, docs/argo.md, docs/auth.md, docs/raft.md, docs/release.md, docs/runbook.md
      Proof: command exit=0 helm lint deploy/helm
- [x] T1.4 Record the NOTES/docs change in the module changelog. Touches: deploy/helm/module-context/changelog/2026-12-08-181522-docs-access-notes.md
      Proof: docs deploy/helm/module-context/changelog/2026-12-08-181522-docs-access-notes.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.3
- AC-002 -> T1.2
- AC-003 -> T1.3
- AC-004 -> T1.1, T1.2, T1.4

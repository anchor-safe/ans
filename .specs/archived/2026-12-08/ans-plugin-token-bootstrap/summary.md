---
report_type: archive_summary
slug: ans-plugin-token-bootstrap
status: completed
docs_language: en
archived_at: 2026-12-08T15:00:58+03:00
goal: "The chart can optionally create a scoped ans identity and Secret for the `ans-plugin` sidecar, so the repo-server no longer receives the backend root token. The chart also bumps to 0.2.0 for the new capability."
---

# Archive Summary: ans-plugin-token-bootstrap

- archived_at: 2026-12-08
- status: completed
- goal: The chart can optionally create a scoped ans identity and Secret for the `ans-plugin` sidecar, so the repo-server no longer receives the backend root token. The chart also bumps to 0.2.0 for the new capability.

## What shipped

- AC-001 Given `argocd.pluginToken.bootstrap=true` When the chart renders Then it creates a ServiceAccount/Role/RoleBinding and a post-install/post-upgrade Job that waits for backend readiness, creates or rotates the named identity with `can_register_apps` and viewer access, and writes `<fullname>-plugin-token`.
- AC-002 Given the same values When `repo-server-patch.yaml` renders Then `ANS_TOKEN` reads the plugin Secret, not `<fullname>-token`.
- AC-003 Given `bootstrap=false` When the chart renders Then no bootstrap Job/RBAC exists and the repo-server patch keeps the root token (current behavior).
- AC-004 The bootstrap path never puts the token in values, logs or rendered ConfigMaps; the Job is idempotent and validates an existing token via `/v1/me`.
- AC-005 Chart/version metadata is 0.2.0 and the release workflow inputs stay consistent.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ans-plugin-token-bootstrap/do.md
- changes.json


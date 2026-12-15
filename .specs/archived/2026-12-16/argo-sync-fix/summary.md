---
report_type: archive_summary
slug: argo-sync-fix
status: completed
docs_language: en
archived_at: 2026-12-16T02:26:49+03:00
goal: "Make automatic Argo CD sync succeed by sending the required `name` (and `appNamespace`) in the sync request body, expose useful Argo error messages/operations, and prepare release 0.7.5."
---

# Archive Summary: argo-sync-fix

- archived_at: 2026-12-16
- status: completed
- goal: Make automatic Argo CD sync succeed by sending the required `name` (and `appNamespace`) in the sync request body, expose useful Argo error messages/operations, and prepare release 0.7.5.

## What shipped

- AC-001 Given a registered Application and a successful hard refresh, When the coordinator calls Argo CD sync, Then the POST body includes `name`/`appNamespace` and apply-only flags, so Argo CD 2.14 accepts it instead of returning 400.
- AC-002 Given Argo returns a non-2xx sync response, When the error is logged/audited, Then it identifies `argo sync HTTP ...` and includes Argo's bounded message while refresh errors remain `argo refresh ...`.
- AC-003 Given the fix and version updates, When local checks run, Then they pass and release references point to 0.7.5, with production values/README updated locally uncommitted.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/argo-sync-fix/do.md
- changes.json


---
report_type: archive_summary
slug: ans-release-0.4.0
status: completed
docs_language: en
archived_at: 2026-12-08T21:21:11+03:00
goal: "Move every release-version reference from 0.3.0 to 0.4.0 so the tag/version"
---

# Archive Summary: ans-release-0.4.0

- archived_at: 2026-12-08
- status: completed
- goal: Move every release-version reference from 0.3.0 to 0.4.0 so the tag/version

## What shipped

- AC-001 Given the tree, When the release workflow's version gate runs, Then `Chart.yaml` `version`/`appVersion` and `versions.env` `ANS_VERSION` are all `0.4.0`.
- AC-002 Given default values, When the chart renders, Then backend and plugin image tags are `0.4.0`.
- AC-003 Given docs and kind/e2e defaults, When a reader copies a command or runs a script, Then they reference `0.4.0`, not `0.3.0`.
- AC-004 Given the chart checks, When lint/render/tests run, Then they pass and no unrelated behavior changes.

## Status

- tasks: 6/6 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ans-release-0.4.0/do.md
- changes.json


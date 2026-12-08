---
report_type: archive_summary
slug: raft-probe-basepath
status: completed
docs_language: en
archived_at: 2026-12-09T01:38:54+03:00
goal: "Ship 0.4.1 with the Raft probe fix: a fresh `basePath: /ans` install must"
---

# Archive Summary: raft-probe-basepath

- archived_at: 2026-12-09
- status: completed
- goal: Ship 0.4.1 with the Raft probe fix: a fresh `basePath: /ans` install must

## What shipped

- AC-001 Given `basePath: /ans`, When the StatefulSet renders, Then every `--raft-probe-urls` entry ends with `/ans`.
- AC-002 Given an empty base path, When the StatefulSet renders, Then the probe URLs are unchanged.
- AC-003 Given the release metadata, When the tag gate runs, Then chart/app/plugin/image tags are all 0.4.1.
- AC-004 Given a fresh `/ans` install, When the three pods start, Then the voters bootstrap and a leader appears.
- AC-005 Given the chart checks, When the package is complete, Then lint/render/subpath/plugin-token tests pass.

## Status

- tasks: 6/6 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/raft-probe-basepath/do.md
- changes.json


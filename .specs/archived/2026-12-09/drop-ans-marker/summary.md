---
report_type: archive_summary
slug: drop-ans-marker
status: completed
docs_language: en
archived_at: 2026-12-09T10:56:36+03:00
goal: "Make ans opt-in per Application with `plugin.name: ans` instead of requiring an"
---

# Archive Summary: drop-ans-marker

- archived_at: 2026-12-09
- status: completed
- goal: Make ans opt-in per Application with `plugin.name: ans` instead of requiring an

## What shipped

- AC-001 Given the standalone CMP manifest and the Helm chart, When they render, Then neither configures `discover`, and `generate` still runs `ans generate`.
- AC-002 Given a source without `ans.yaml`, When the Application sets `plugin.name: ans`, Then ans renders it; without `plugin.name`, Argo CD uses native detection, and a leftover `ans.yaml` in a plain source is still skipped.
- AC-003 Given the docs, demo and release metadata, When reviewed, Then every example selects the plugin by name, no step requires `ans.yaml`, and chart/app/plugin/image tags are 0.5.0 with all checks passing.

## Status

- tasks: 10/10 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/drop-ans-marker/do.md
- changes.json


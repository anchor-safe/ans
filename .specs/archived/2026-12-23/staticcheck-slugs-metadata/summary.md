---
report_type: archive_summary
slug: staticcheck-slugs-metadata
status: completed
docs_language: en
archived_at: 2026-12-23T12:48:59+03:00
goal: "Restore green CI after 0.9.0 by fixing the staticcheck findings in the new metadata test/helper code without changing runtime behavior."
---

# Archive Summary: staticcheck-slugs-metadata

- archived_at: 2026-12-23
- status: completed
- goal: Restore green CI after 0.9.0 by fixing the staticcheck findings in the new metadata test/helper code without changing runtime behavior.

## What shipped

- AC-001 Given the repository, When `staticcheck ./...` runs, Then it exits 0 with no findings.
- AC-002 Given the metadata API tests, When `go test ./internal/api/` runs, Then GET status codes are checked explicitly and all tests pass.
- AC-003 Given the repository, When `make verify`, `make ui-check`, `make helm-lint`, and plugin bootstrap run, Then they pass.

## Status

- tasks: 3/3 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/staticcheck-slugs-metadata/do.md
- changes.json


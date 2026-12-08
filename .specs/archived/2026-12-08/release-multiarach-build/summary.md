---
report_type: archive_summary
slug: release-multiarach-build
status: completed
docs_language: en
archived_at: 2026-12-08T23:10:45+03:00
goal: "Make `linux/amd64,linux/arm64` release builds finish inside the workflow timeout:"
---

# Archive Summary: release-multiarach-build

- archived_at: 2026-12-08
- status: completed
- goal: Make `linux/amd64,linux/arm64` release builds finish inside the workflow timeout:

## What shipped

- AC-001 Given buildx with `TARGETARCH`, When the backend image builds, Then Go and the UI run on `$BUILDPLATFORM` and the binary targets `$TARGETARCH`.
- AC-002 Given the plugin image, When it builds for amd64 or arm64, Then `ans`, `helm` and `kustomize` are all for the target architecture.
- AC-003 Given local amd64 builds, When they complete, Then both images run the expected binaries.
- AC-004 Given the release workflow, When the tag is re-run, Then the backend/plugin builds complete within the 45m limit.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/release-multiarach-build/do.md
- changes.json


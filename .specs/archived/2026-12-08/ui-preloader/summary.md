---
report_type: archive_summary
slug: ui-preloader
status: completed
docs_language: en
archived_at: 2026-12-08T21:10:25+03:00
goal: "Make navigation and reveal feel deliberate: a thin route progress bar, a single"
---

# Archive Summary: ui-preloader

- archived_at: 2026-12-08
- status: completed
- goal: Make navigation and reveal feel deliberate: a thin route progress bar, a single

## What shipped

- AC-001 Given a route change, When navigation starts, Then a 2px progress bar appears under the top edge and disappears without layout shift.
- AC-002 Given a route whose data is still loading after ~350ms, When the delay is exceeded, Then the Harbor preloader appears (sign only, no text) and hides when pending requests finish; fast loads never show it.
- AC-003 Given a top-level page change, When the page renders, Then the content fades in; switching between secrets in the same project does not remount or refetch the project.
- AC-004 Given a fresh page load, When the HTML paints before React, Then the Harbor boot splash shows and fades out after mount.
- AC-005 Given reduced motion, When any transition runs, Then the bar/overlay do not animate; the app remains usable.
- AC-006 Given the suite, When the card is complete, Then UI tests/build and the Go suite pass.
- AC-007 Given a secret detail, When Reveal is pressed, Then values fade/blur in; When Hide is pressed, Then values fade out before masking; a rapid Hide→Reveal cancels the pending mask.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ui-preloader/do.md
- changes.json


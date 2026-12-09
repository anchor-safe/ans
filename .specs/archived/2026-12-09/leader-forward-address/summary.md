---
report_type: archive_summary
slug: leader-forward-address
status: completed
docs_language: en
archived_at: 2026-12-09T12:49:15+03:00
goal: "Ship 0.5.1 with the leader-forwarding fix: followers must forward HTTP to the"
---

# Archive Summary: leader-forward-address

- archived_at: 2026-12-09
- status: completed
- goal: Ship 0.5.1 with the leader-forwarding fix: followers must forward HTTP to the

## What shipped

- AC-001 Given a leader change or StatefulSet rollout, When a follower forwards an API request, Then it dials the advertised DNS name and the ingress returns 200 for every replica.
- AC-002 Given a secret change, When the refresh runs, Then Argo receives a hard refresh for the registered application with `decision=allow`, and the new value reaches the workload.
- AC-003 Given the release metadata, When the version gate and chart checks run, Then chart, app, plugin and image tags are 0.5.1 and docs, e2e and install notes agree.

## Status

- tasks: 8/8 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/leader-forward-address/do.md
- changes.json


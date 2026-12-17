---
report_type: archive_summary
slug: ci-ansible-examples
status: completed
docs_language: en
archived_at: 2026-12-17T15:02:06+03:00
goal: "Add a single-job GitLab CI example that resolves ans references and applies manifests, plus a reusable Ansible lookup plugin and example playbook for fetching secrets into templates."
---

# Archive Summary: ci-ansible-examples

- archived_at: 2026-12-17
- status: completed
- goal: Add a single-job GitLab CI example that resolves ans references and applies manifests, plus a reusable Ansible lookup plugin and example playbook for fetching secrets into templates.

## What shipped

- AC-001 Given a GitLab CI job with `ANS_BACKEND` and a masked `ANS_TOKEN`, When the job runs, Then it resolves `<ans:...>` placeholders in one job and applies the rendered YAML without storing artifacts or printing values.
- AC-002 Given an Ansible controller with `ANS_BACKEND` and `ANS_TOKEN`/`ANS_TOKEN_FILE`, When a playbook uses `lookup('ans', 'project/env/secret#field')`, Then the lookup calls `/v1/resolve`, returns values fail-closed, and the example playbook/template renders them with `no_log: true`.
- AC-003 Given the examples and plugin, When local syntax/behavior checks run, Then the example files parse, the Ansible lookup works against a mock backend, and the existing repository checks remain green.

## Status

- tasks: 5/5 completed
- verify: skipped (optional)

## Snapshot

- mode: move-based (active files removed after archive)

## Evidence

Verify phase skipped (optional); evidence is in the `Proof:` lines of do.md.

## Contents

- trace-meta.json
- specs/ci-ansible-examples/do.md
- changes.json


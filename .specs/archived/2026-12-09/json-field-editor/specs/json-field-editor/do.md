# Edit JSON fields in place with a tree editor

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md
Baseline: worktree:acb897e50d2c2770

## Goal

Let a user edit a JSON object/array field from the secret form without switching
the whole secret editor to JSON mode, and ship it in 0.5.3.
Out: changing the secret wire format or treating plain scalar text as JSON.

## Acceptance Criteria

- AC-001 Given a field whose value parses as an object or array, When the fields editor renders, Then the raw one-line input is replaced by a compact JSON summary with an Edit action; other fields keep the normal input.
- AC-002 Given the edit dialog, When the user edits in Tree mode, Then keys, types (string/number/boolean/null/object/array), nested values, add key/item and remove work, and Apply stores valid compact JSON.
- AC-003 Given Raw mode, When the text is invalid or not an object/array, Then Apply is blocked with an error; valid JSON can be formatted, minified and applied.
- AC-004 Given 0.5.3 metadata, When the UI tests/build, version gate and chart checks run, Then they pass.

## Scope

- In: `ui/src/jsonTree.ts`, `ui/src/jsonTree.test.ts`, `ui/src/components/JsonFieldEditor.test.ts`, `ui/src/components/JsonFieldEditor.tsx`, `ui/src/components/SecretFieldsEditor.tsx`, `ui/module-context/context.md`, `ui/module-context/changelog/2026-12-09-142457-json-field-editor.md`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/helm/plugin-token-bootstrap.sh`, `deploy/helm/module-context/changelog/2026-12-09-142457-release-0.5.3.md`, `deploy/plugin/module-context/changelog/2026-12-09-142457-release-0.5.3.md`, `test/module-context/changelog/2026-12-09-142457-release-0.5.3.md`, `.speckeep/changelog/2026-12-09-142457-release-0.5.3.md`
- Out: JSON scalar auto-detection, changing `JsonValueView`, new dependencies, backend/API changes.

## Tasks

- [x] T1.1 Add pure helpers for JSON type detection, conversion, validation, summary and unique keys. Touches: ui/src/jsonTree.ts
      Proof: code ui/src/jsonTree.ts
- [x] T1.2 Build the JSON field dialog with an editable tree and a Raw tab. Touches: ui/src/components/JsonFieldEditor.tsx
      Proof: code ui/src/components/JsonFieldEditor.tsx
- [x] T1.3 Replace the raw input for structured fields with a summary and Edit action. Touches: ui/src/components/SecretFieldsEditor.tsx
      Proof: code ui/src/components/SecretFieldsEditor.tsx
- [x] T1.4 Test the JSON tree helpers and the editor interactions. Touches: ui/src/jsonTree.test.ts, ui/src/components/JsonFieldEditor.test.ts
      Proof: test ui/src/components/JsonFieldEditor.test.ts JsonFieldEditor
- [x] T1.5 Document the editor in the UI context. Touches: ui/module-context/context.md
      Proof: docs ui/module-context/context.md
- [x] T1.6 Move chart/app/plugin and image tags to 0.5.3. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.7 Record the release in changelogs. Touches: ui/module-context/changelog/2026-12-09-142457-json-field-editor.md, deploy/helm/module-context/changelog/2026-12-09-142457-release-0.5.3.md, deploy/plugin/module-context/changelog/2026-12-09-142457-release-0.5.3.md, test/module-context/changelog/2026-12-09-142457-release-0.5.3.md, .speckeep/changelog/2026-12-09-142457-release-0.5.3.md
      Proof: docs ui/module-context/changelog/2026-12-09-142457-json-field-editor.md
- [x] T1.8 Run the UI tests/build, version gate and chart checks. Touches: ui/src/jsonTree.test.ts
      Proof: command exit=0 npm --prefix ui test

## Acceptance Coverage

- AC-001 -> T1.3
- AC-002 -> T1.1, T1.2
- AC-003 -> T1.2, T1.4
- AC-004 -> T1.6, T1.8

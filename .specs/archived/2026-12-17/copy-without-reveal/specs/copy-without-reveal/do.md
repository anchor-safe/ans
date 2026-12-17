# Copy secret values without revealing

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md, docs/ui.md
Baseline: worktree:913224c57bc0a823

## Goal
Let a permitted user copy one masked field or the whole secret as JSON to the clipboard without revealing values on screen, while keeping the existing backend authorization and audit events.
Out: backend API/audit changes, new permissions, automatic clipboard clearing, or production repositories.

## Acceptance Criteria
- AC-001 Given a masked secret, When the user copies a field, Then the UI fetches only that field, writes the value to the clipboard, keeps it masked and shows no secret value in the DOM or messages.
- AC-002 Given a masked secret, When the user chooses Copy JSON, Then the UI fetches the secret, writes a pretty-printed fields JSON object to the clipboard, keeps values masked and does not reveal them.
- AC-003 Given a missing/forbidden field, network error or clipboard failure, When the user tries to copy, Then the UI shows a value-free error and does not leave a previously copied secret in the clipboard as a new success.
- AC-004 Given a pending copy request, When the selected secret changes or another copy starts, Then the stale response is ignored and does not write to the clipboard.

## Scope
- In: ui/src/api.ts, ui/src/components/SecretDetail.tsx, ui/src/api.test.ts, ui/src/components/SecretDetail.test.ts, docs/ui.md, ui/module-context, module changelogs, .speckeep/changelog, .specs/active/copy-without-reveal
- Out: backend handlers, audit operation names, permissions, release metadata

## Tasks
- [x] T1.1 Add the single-field API call and masked Copy / Copy JSON actions that write only to the clipboard without setting revealed values. Touches: ui/src/api.ts, ui/src/components/SecretDetail.tsx
      Proof: code ui/src/components/SecretDetail.tsx
- [x] T1.2 Add component and API tests for masked field/JSON copy, value-free errors, clipboard failure and stale requests. Touches: ui/src/components/SecretDetail.test.ts, ui/src/api.test.ts
      Proof: test ui/src/components/SecretDetail.test.ts
- [x] T1.3 Document copy-without-reveal behavior and audit semantics, and update module history. Touches: docs/ui.md, ui/module-context/context.md, ui/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/ui.md
- [x] T1.4 Run repository checks and record proof. Touches: .specs/active/copy-without-reveal/proof-checks.log
      Proof: manual .specs/active/copy-without-reveal/proof-checks.log

## Acceptance Coverage
- AC-001 -> T1.1, T1.2
- AC-002 -> T1.1, T1.2
- AC-003 -> T1.1, T1.2
- AC-004 -> T1.1, T1.2

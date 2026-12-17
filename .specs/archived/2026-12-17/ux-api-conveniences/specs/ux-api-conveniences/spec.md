# 0.8.0 UX and API conveniences

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md, internal/api/module-context/context.md, internal/store/module-context/context.md, cmd/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: copy helpers, global quick open, editor import/export with discard guards, audit deep links, generic usage tracking with owners for Argo/Ansible/GitLab/other consumers, dry-run reference check (API + CLI), same-project secret copy/promote, and 0.8.0 version metadata.
- Out of scope: cross-project copy, secret version history/rollback, field-level ACLs, clipboard clearing, automatic Ansible/GitLab instrumentation, pushing tags/releases, or production repositories.

## Goal

Make daily secret work in the UI faster and safer, show where and by whom a secret is used beyond Kubernetes (Argo CD, Ansible, GitLab CI and other consumers), and give CI/automation value-free validation plus server-side promotion. Success is visible when usage records carry location, owner and registering identity, users can navigate/copy without revealing values, references can be checked without values, promotion is atomic, and release metadata is consistently 0.8.0.

## Primary User Flow

1. A user opens the secret workspace, copies a field reference or secret path, finds secrets from any page with Ctrl/Cmd+K, and checks audit history or the "Used by" panel (kind, name, location, owner, registered by, fields).
2. Editors import `.env`/JSON into a draft, copy JSON/.env/YAML without revealing, and are warned before losing unsaved edits.
3. Argo CD, GitLab CI, Ansible or other automation registers its usage with a scoped token: kind, name, location, owner and refs; the backend records registered_by. CI runs `ans check` to validate refs without values; an editor promotes a secret to another environment.

## Context

- The reference index already stores `AppRef` records and reverse field links; it is used by Argo CD but the data shape can be extended additively for non-Kubernetes consumers without a new bucket or backup schema.
- Secret values must stay authorized, audited and out of Git/logs; every new UI action must preserve fail-closed behavior and value-free errors.

## Requirements

- RQ-001 Masked UI copies a field reference `<ans:p/e/s#field>` and secret path `p/e/s` with no backend call and no audit event; failures are value-free.
- RQ-002 Ctrl/Cmd+K opens a metadata-only quick search over visible projects, environments and secrets, supports keyboard navigation and copies a secret reference; it never requests secret values.
- RQ-003 The secret editor imports `.env`/JSON files into the draft, and masked secret detail copies JSON, `.env` and YAML; editing warns before discarding unsaved changes on cancel, in-app navigation and browser unload.
- RQ-004 Admin secret detail links to the audit page prefilled with `project/env/secret`; audit reads those query parameters and shows the filtered log.
- RQ-005 Usage records carry `kind`, optional `namespace`/`project`, `name`, location (`source_repo`, `source_path`, `source_revision`), `owner`, backend-filled `registered_by`, `refs` and `updated_at`; legacy Argo records read as `kind=argocd` and `POST /v1/applications/refs` stays compatible. `GET /v1/projects/{p}/envs/{e}/secrets/{s}/refs` returns usages filtered to that secret, requires view access, carries no values, and sorts deterministically.
- RQ-006 `POST /v1/usages` registers/replaces a usage (empty refs clear it) using the existing registration capability plus view access to every referenced secret; `ans usage register` supports the same fields and `--clear`; audit emits `usage_register`. This lets Argo CD, GitLab CI, Ansible and other automation record where and by whom a secret is used.
- RQ-007 `POST /v1/check` accepts the resolve request shape, returns `200 {"ok":true}` when all refs resolve, or the same 400/403/404 error envelopes as resolve without values; it audits op `check`. `ans check [refs...]` also accepts YAML on stdin and maps failures to existing exit codes.
- RQ-008 `POST /v1/projects/{p}/envs/{e}/secrets/{s}/copy` copies all fields atomically within the same project after checking source view and target edit rights; `overwrite` defaults false, existing target returns 409, success audits `secret_copy` with source + target scope and refreshes the target; UI provides a copy/promote dialog.
- RQ-009 Audit events gain additive `source_project`/`source_env`/`source_secret` fields shown in the audit detail when present.
- RQ-010 Release metadata, image/chart defaults and docs are bumped consistently to 0.8.0 without tagging or pushing.

## Acceptance Criteria

### AC-001 Reference and path copy
- Why: reuse in Argo/CI/Ansible without collecting values.
- Given a visible secret, When the user copies a field reference or secret path, Then the clipboard receives the exact string and no API request or audit event is made; failures show no values.
- Evidence: UI component tests and network mock assertions.

### AC-002 Global quick open
- Why: direct navigation as projects grow.
- Given visible metadata, When the user presses Ctrl/Cmd+K and searches/selects a result, Then the UI filters metadata only, navigates on Enter/click, and can copy a secret reference without revealing values.
- Evidence: pure search tests + component test with mocked metadata APIs.

### AC-003 Import/export and unsaved-edit guard
- Why: move configs safely and avoid lost drafts.
- Given an editor draft, When the user imports `.env`/JSON or copies masked JSON/.env/YAML, Then parsing/serialization is correct and clipboard writes contain no visible values; When leaving a dirty draft, Then the UI asks for confirmation (and uses `beforeunload` for reload/close).
- Evidence: format helper tests, component tests, and manual checklist entry.

### AC-004 Audit deep link
- Why: inspect secret activity in one click.
- Given an admin viewing a secret, When they open History, Then `/audit` loads with project/env/secret filters prefilled; non-admins do not see the link.
- Evidence: UI test for link visibility and query initialization.

### AC-005 Usage visibility and registration
- Why: know where and by whom secrets are used across Kubernetes, servers and CI.
- Given registered usages, When the secret detail loads or calls the refs endpoint, Then only usages for that secret appear with matching refs, kind, location, owner and registered_by, and no secret values; unauthorized callers get 403 and an unavailable index gets 503. Given a token with registration capability and view access, When it calls `POST /v1/usages` or `ans usage register`, Then the record appears for those secrets, `registered_by` is the caller, empty refs clear it, and missing capability/view access fails closed; legacy Argo registration remains compatible.
- Evidence: store/API/client/CLI/UI tests plus a legacy-record compatibility test.

### AC-006 Dry-run reference check
- Why: fail CI before deploy without exposing secrets.
- Given valid/invalid/forbidden refs, When `POST /v1/check` or `ans check` runs, Then no values are returned, success is 200/exit 0, and forbidden/missing/invalid stay distinguishable as 403/404/400/2/4; audit records `check`.
- Evidence: Go API/client/CLI tests and command output check.

### AC-007 Server-side secret copy/promote
- Why: promote without moving plaintext through the browser.
- Given a source secret and target env/secret in the same project, When an authorized editor copies, Then fields are cloned atomically, overwrite/conflict rules hold, unauthorized writes fail closed, the target refresh event fires, and audit shows source + target; the UI dialog handles conflict and overwrite.
- Evidence: Go API tests and a UI dialog test.

### AC-008 Release metadata 0.8.0
- Why: prepare the release without publishing it.
- Given the repository before tagging, When version checks run, Then chart version/appVersion, image tags, plugin `ANS_VERSION`, e2e/helm test defaults and docs examples agree on 0.8.0.
- Evidence: version grep + repository checks; no tag or push.

## Assumptions

- Existing `/v1/projects/{p}` metadata is sufficient for quick search; the UI fetches visible project details only when quick open is opened and never calls reveal endpoints.
- Copy supports same-project env/secret targets only; cross-project copy is deferred.
- `.env` is `KEY=value` with comments, optional `export`, quoted values and no variable expansion; imported field names/values obey existing editor validation.
- Usage registration reuses the existing registration capability (`can_register_apps`) and requires view access to every referenced secret; automatic registration hooks inside Ansible/GitLab are documented examples, not new plugins in this package.
- Adding audit source fields and usage metadata is backward-compatible JSON over the existing reference bucket.

## Edge Cases

- Missing references, forbidden refs, invalid refs, backend/audit failures, reference index unavailable, target exists, target equals source, stale drafts and clipboard denial must produce actionable value-free errors.
- Quick open with no projects, no matches, slow project detail fetches, and keyboard wrapping.
- Copying while masked never stores fetched values in revealed state or DOM; stale/competing copy requests are ignored.
- Generic usage validation rejects missing kind/name, bad control characters/overlong fields; clearing a missing usage is idempotent; legacy Argo records without kind/registered_by remain readable and updateable.

## Open Questions

- none

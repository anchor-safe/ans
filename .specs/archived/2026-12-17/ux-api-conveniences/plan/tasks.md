# 0.8.0 UX and API conveniences Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `contracts/api.md`.
Outputs: ordered implementation tasks with mapped acceptance coverage and observable proofs.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/audit/audit.go`, `internal/store/store.go`, `internal/api/applications.go`, `internal/api/handlers.go`, `internal/api/secrets.go`, `internal/api/check.go`, `internal/api/usages.go`, `internal/api/router.go` | T1.1–T1.6 |
| `internal/client/client.go`, `internal/client/client_test.go`, `cmd/ans/check.go`, `cmd/ans/check_test.go`, `cmd/ans/usage.go`, `cmd/ans/usage_test.go`, `cmd/ans/main.go` | T2.1–T2.3 |
| `ui/src/api.ts`, `ui/src/secretFormats.ts`, UI components and pages | T2.4, T3.1–T4.3 |
| docs, release metadata, module contexts | T5.1–T5.4 |

## Implementation Context

- MVP Goal: generic usage tracking (Argo/Ansible/GitLab/other), masked copy/navigation, value-free validation and same-project secret copy for 0.8.0.
- Acceptance Boundaries: AC-001 through AC-008.
- Key Rules: fail closed on auth/validation/audit failures; never return, log, render or store secret values outside authorized paths; additive API/audit/record changes only; no tag/push.
- Data/Domain Invariants: no storage bucket/schema migration; legacy `AppRef` keys keep 4-part form, non-argocd usage keys are kind-prefixed; refs endpoint filters to requested secret; copy is atomic in one project lock; check never returns values.
- Contracts/Protocols: `contracts/api.md` (refs, check, copy, usages, audit source fields).
- Proof Signals: Go tests for store/refindex, handlers, client and CLI; Vitest for helpers/components; full repo checks; version grep for 0.8.0.
- Out of Scope: cross-project copy, version history, field ACL changes, auto-instrumentation inside Ansible/GitLab, tags/push, production repos.

## Phase 1: Backend contracts and generic usage model

Goal: extend the reference model compatibly and add additive endpoints before clients depend on them.

- [x] T1.1 Add optional audit source scope fields and JSON/test coverage. Touches: internal/audit/audit.go, internal/audit/audit_test.go
      Proof: test internal/audit/audit_test.go TestEventSourceScopeIsOptional
- [x] T1.2 Extend `store.AppRef` for generic usages (`kind`, `owner`, `registered_by`, validation, kind-aware key preserving legacy argocd keys) and update refindex/store tests for legacy/new records. Touches: internal/store/store.go, internal/store/refindex/refindex.go, internal/store/storetest/refs.go
      Proof: test internal/store/storetest/refs.go RunReferences
- [x] T1.3 Add `POST /v1/usages` registration/clear with capability + secret-view checks, backend `registered_by`, `usage_register` audit, generic validation and legacy Argo compatibility; add API tests. Touches: internal/api/usages.go, internal/api/applications.go, internal/api/router.go, internal/api/usages_test.go, internal/api/applications_test.go
      Proof: test internal/api/usages_test.go TestRegisterUsage
- [x] T1.4 Add secret usage refs endpoint returning generic usages filtered to the secret, with auth/existence checks and compatibility tests for old Argo records. Touches: internal/api/applications.go, internal/api/router.go, internal/api/applications_test.go
      Proof: test internal/api/applications_test.go TestGetSecretUsages
- [x] T1.5 Add `POST /v1/check` sharing resolve validation/auth/read logic without values and auditing `check`; add API tests. Touches: internal/api/handlers.go, internal/api/check.go, internal/api/router.go, internal/api/check_test.go
      Proof: test internal/api/check_test.go TestCheckValueFree
- [x] T1.6 Add same-project secret copy endpoint with overwrite/conflict rules, atomic audit/source scope and refresh notification; add API tests. Touches: internal/api/secrets.go, internal/api/router.go, internal/api/secret_copy_test.go
      Proof: test internal/api/secret_copy_test.go TestCopySecret

## Phase 2: Client, CLI and UI API layer

Goal: expose the new backend contracts to CLI and UI without changing existing flows.

- [x] T2.1 Add typed client methods (`Check`, `SecretRefs`, `CopySecret`, `UpsertUsage`) and tests. Touches: internal/client/client.go, internal/client/client_test.go
      Proof: test internal/client/client_test.go TestUsageCheckAndCopyMethods
- [x] T2.2 Add `ans check [refs...]` with stdin YAML collection and exit-code tests. Touches: cmd/ans/check.go, cmd/ans/check_test.go, cmd/ans/main.go
      Proof: test cmd/ans/check_test.go TestCheckCommandArgsAndStdin
- [x] T2.3 Add `ans usage register` with kind/name/namespace/project/location/owner flags, ref arguments and `--clear`, with tests. Touches: cmd/ans/usage.go, cmd/ans/usage_test.go, cmd/ans/main.go
      Proof: test cmd/ans/usage_test.go TestUsageRegisterCommand
- [x] T2.4 Add UI API types/methods for usages/refs/check/copy and 409 `secret_exists` error mapping; add API tests. Touches: ui/src/api.ts, ui/src/api.test.ts
      Proof: test ui/src/api.test.ts reads secret usages, checks refs and copies a secret

## Phase 3: UI core conveniences

Goal: deliver copy helpers, import/export/discard protection and audit history.

- [x] T3.1 Add pure `.env`/YAML/JSON conversion and `.env`/JSON import helpers with Vitest coverage. Touches: ui/src/secretFormats.ts, ui/src/secretFormats.test.ts
      Proof: test ui/src/secretFormats.test.ts serializes sorted .env and YAML with safely quoted values
- [x] T3.2 Add field-reference/path copy, masked JSON/.env/YAML copy, admin audit link and icon support to secret detail; update tests. Touches: ui/src/components/SecretDetail.tsx, ui/src/components/SecretDetail.test.ts, ui/src/components/icons.tsx
      Proof: test ui/src/components/SecretDetail.test.ts copies field references and the secret path without an API call
- [x] T3.3 Add file import to the secret fields editor and unsaved-edit discard protection for cancel/navigation/unload; add tests. Touches: ui/src/components/SecretFieldsEditor.tsx, ui/src/components/SecretFieldsEditor.test.ts, ui/src/components/SecretForm.tsx, ui/src/components/SecretForm.test.ts, ui/src/hooks/useUnsavedChanges.ts
      Proof: test ui/src/components/SecretForm.test.ts guards browser unload and internal navigation when dirty
- [x] T3.4 Prefill audit filters from URL query params and display audit source fields in event details; add tests. Touches: ui/src/pages/Audit.tsx, ui/src/pages/Audit.test.ts, ui/src/audit.ts, ui/src/audit.test.ts
      Proof: test ui/src/pages/Audit.test.ts prefills filters from the URL query and requests the filtered log

## Phase 4: Usage, quick open and copy/promote UI

Goal: connect the new backend reads/writes and search to the workspace.

- [x] T4.1 Add Ctrl/Cmd+K quick open over metadata (projects/environments/secrets), keyboard navigation and secret reference copy; add component tests. Touches: ui/src/components/QuickOpen.tsx, ui/src/components/QuickOpen.test.ts, ui/src/components/Layout.tsx, ui/src/components/Layout.test.ts
      Proof: test ui/src/components/QuickOpen.test.ts opens with Ctrl+K, copies a field reference and navigates with Enter
- [x] T4.2 Add `Used by` panel showing usage kind, name/location, owner, registered_by and matching fields with loading/empty/error/list states; add tests. Touches: ui/src/components/SecretUsage.tsx, ui/src/components/SecretUsage.test.ts, ui/src/components/SecretDetail.tsx, ui/src/components/SecretDetail.test.ts
      Proof: test ui/src/components/SecretUsage.test.ts lists usage kind, location, owner, registrar and fields
- [x] T4.3 Add same-project copy/promote dialog with target env/secret, overwrite/conflict handling and refresh; add tests. Touches: ui/src/components/SecretCopyDialog.tsx, ui/src/components/SecretCopyDialog.test.ts, ui/src/components/SecretDetail.tsx, ui/src/components/SecretDetail.test.ts, ui/src/pages/Environment.tsx, ui/src/pages/EnvironmentFlow.test.ts
      Proof: test ui/src/components/SecretCopyDialog.test.ts copies a secret to the selected environment and reports success

## Phase 5: Validation, docs and 0.8.0 metadata

Goal: leave the package reviewable, documented and consistently versioned.

- [x] T5.1 Update user/operator docs and GitLab/Ansible examples for generic usage registration, copy, quick open, import/export, audit links, used-by, check and copy/promote. Touches: docs/ui.md, docs/runbook.md, README.md, examples/gitlab-ci/README.md, examples/ansible/README.md
      Proof: docs docs/ui.md
- [x] T5.2 Bump release metadata, image/chart defaults, e2e/test defaults and versioned docs/examples to 0.8.0 without tagging or pushing. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/helm/values-production.example.yaml, deploy/plugin/versions.env, deploy/backend/Dockerfile, test/helm/plugin-token-bootstrap.sh, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, docs/argo.md, docs/quickstart.md, docs/raft.md, docs/release.md, README.md, examples/gitlab-ci/Dockerfile, examples/gitlab-ci/README.md
      Proof: chore deploy/helm/Chart.yaml
- [x] T5.3 Update touched module contracts and write one changelog fragment per touched module. Touches: ui/module-context/context.md, ui/module-context/changelog/, internal/api/module-context/context.md, internal/api/module-context/changelog/, internal/audit/module-context/context.md, internal/audit/module-context/changelog/, internal/client/module-context/context.md, internal/client/module-context/changelog/, internal/store/module-context/context.md, internal/store/module-context/changelog/, internal/store/refindex/module-context/context.md, internal/store/refindex/module-context/changelog/, cmd/module-context/context.md, cmd/module-context/changelog/, deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/, deploy/plugin/module-context/context.md, deploy/plugin/module-context/changelog/, test/module-context/context.md, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs ui/module-context/context.md
- [x] T5.4 Run full repository checks and record command evidence. Touches: .specs/active/ux-api-conveniences/proof-checks.log
      Proof: manual .specs/active/ux-api-conveniences/proof-checks.log

## Acceptance Coverage

- AC-001 -> T3.2, T4.1
- AC-002 -> T2.4, T4.1
- AC-003 -> T3.1, T3.2, T3.3, T4.1
- AC-004 -> T3.2, T3.4
- AC-005 -> T1.2, T1.3, T1.4, T2.1, T2.3, T2.4, T4.2
- AC-006 -> T1.5, T2.1, T2.2
- AC-007 -> T1.1, T1.6, T2.1, T2.4, T4.3
- AC-008 -> T1.1, T3.4, T5.2

## Notes

- Keep each task's `Proof:` populated via `speckeep task close` after its focused test passes.
- If an implementation detail changes a contract, update `spec.md`, `plan.md` and `contracts/api.md` together before continuing.

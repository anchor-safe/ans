# Default Viewer Access Tasks

## Phase Contract

Inputs: `spec.md` for `default-viewer`; no plan (express mode).
Outputs: ordered backend, UI and validation tasks with acceptance coverage.
Stop if: authz behavior cannot be expressed without changing the spec.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/authz/authz.go, internal/authz/authz_test.go | T1.1 |
| internal/authz/authztest/storetest.go | T1.2 |
| internal/api/identities.go, internal/api/me.go | T2.1 |
| internal/api/identities_test.go, internal/api/matrix_test.go | T2.2 |
| ui/src/api.ts, ui/src/permissions.ts, ui/src/permissions.test.ts | T3.1, T3.2 |
| ui/src/pages/Access.tsx | T3.2 |
| ui/src/pages/Project.tsx | T3.3 |
| docs/auth.md, docs/ui.md, internal/CONTEXT.md, ui/CONTEXT.md | T4.1 |
| docs/ui/admin-access.png | T4.3 |

## Implementation Context

- MVP Goal: an identity with `default_viewer` reads/reveals every project, with write access only where a project or secret `editor` binding applies.
- Acceptance Boundaries: AC-001 through AC-007; core authz and API first, UI next.
- Key Rules: deny by default for identities without the flag; default viewer is read/reveal only; editor bindings are the only write override; admin/root stay editor everywhere; reveals and identity changes stay audited.
- Data/Domain Invariants: the strongest role wins; viewer is the baseline, never a downgrade of an editor binding; the flag is per identity and off unless set; admin plus flag behaves as admin.
- Contracts/Protocols: identity JSON gains additive `default_viewer`; `/v1/identities` create/update/list and `/v1/me` expose it; no route or schema change; old JSON decodes `false`.
- Proof Signals: authz unit tests, store round-trip, API identity/matrix tests, Vitest permission tests, `go test -race` and `make ui-check`, browser pass.
- Out of Scope: per-project exclusions, a metadata-only role, global editor, groups, per-field ACL, CLI flags, schema migration.
- DEC-001: the field is `default_viewer` (JSON) / `DefaultViewer` (Go) / `default_viewer` (TypeScript).
- DEC-002: admin and default viewer are mutually exclusive in the UI; the API normalizes `default_viewer` to false when `admin` is true.
- DEC-003: explicit `viewer` bindings remain valid but are redundant with the flag; they are not removed.
- DEC-004: there are no exclusions; editor bindings are the only override.
- DEC-005: future projects need no ACL backfill; resolution happens per request from the flag.
- DEC-006: the UI warning says the identity can reveal every secret in the workspace; it is not a metadata-only role.

## Phase 1: Authorization Core

Goal: make the flag part of role resolution without weakening deny-by-default.

- [x] T1.1 Add the flag and baseline viewer resolution — `RoleFor`/`RoleForSecret` default to viewer, `CanView` covers every project, and edit checks stay binding-only. Touches: internal/authz/authz.go, internal/authz/authz_test.go
      Proof: code internal/authz/authz.go
- [x] T1.2 Persist the flag through the identity store contract — the round-trip test proves `default_viewer` survives memory, bbolt and Raft serialization. Touches: internal/authz/authztest/storetest.go
      Proof: test internal/authz/authztest/storetest.go

## Phase 2: API Contract

Goal: expose the flag on identities and `/v1/me`, and prove the access matrix.

- [x] T2.1 Add `default_viewer` to identity and me payloads — create, update, list and `/v1/me` carry it; admin writes normalize it to false. Touches: internal/api/identities.go, internal/api/me.go
      Proof: code internal/api/identities.go
- [x] T2.2 Prove the API matrix — create/list/update/me expose the flag, a default viewer reads and reveals every project, writes return 403 without an editor binding, and project/secret editor bindings override. Touches: internal/api/identities_test.go, internal/api/matrix_test.go
      Proof: test internal/api/identities_test.go TestDefaultViewerIdentity

## Phase 3: UI

Goal: let admins create the identity and make the workspace reflect viewer-by-default correctly.

- [x] T3.1 Teach types and permissions about the flag — `roleFor`, `canView`, `canEdit` and tests cover viewer baseline plus project/secret editor overrides. Touches: ui/src/api.ts, ui/src/permissions.ts, ui/src/permissions.test.ts
      Proof: test ui/src/permissions.test.ts
- [x] T3.2 Add the Access control — the dialog has a mutually exclusive "Viewer on all projects" checkbox, the list shows a badge, and the warning explains workspace-wide reveal. Touches: ui/src/pages/Access.tsx, ui/src/api.ts, ui/src/api.test.ts
      Proof: code ui/src/pages/Access.tsx
- [x] T3.3 Reflect the baseline in the project header — a default viewer without a project binding sees the viewer role and copy that editing is limited to editor scopes. Touches: ui/src/pages/Project.tsx
      Proof: code ui/src/pages/Project.tsx

## Phase 4: Validation

Goal: document the security trade-off and prove the feature end to end.

- [x] T4.1 Document the access model and warning — auth/UI docs and module contexts describe the flag, its reveal scope, and the editor override. Touches: docs/auth.md, docs/ui.md, internal/CONTEXT.md, ui/CONTEXT.md
      Proof: docs docs/auth.md
- [x] T4.2 Run backend and UI gates — authz/API race tests, Vitest permissions tests and the embedded build pass. Touches: internal/api/matrix_test.go, ui/src/permissions.test.ts
      Proof: test internal/api/matrix_test.go TestEndpointRoleMatrix
- [x] T4.3 Record the browser pass — create a default viewer, see a newly created project without an ACL change, edit only an editor-bound project, revoke the flag, and refresh the Access screenshot. Touches: docs/ui.md, docs/ui/admin-access.png
      Proof: docs docs/ui/admin-access.png

## Acceptance Coverage

- AC-001 -> T1.1, T2.1, T2.2, T3.1, T3.2, T4.3
- AC-002 -> T1.1, T2.2, T3.1, T3.3, T4.3
- AC-003 -> T1.1, T2.2, T3.1, T3.3, T4.3
- AC-004 -> T2.1, T2.2, T3.2, T4.3
- AC-005 -> T1.2, T2.2, T3.1
- AC-006 -> T1.1, T2.2, T3.1, T4.3
- AC-007 -> T2.2, T3.2, T4.1, T4.3

## Notes

- Keep the API additive: old clients ignore `default_viewer`, old identity JSON reads false.
- Reuse the existing authz tests rather than adding a parallel role system.
- If a test needs a default viewer, construct `authz.Identity{DefaultViewer: true}` directly; do not add a new store method.

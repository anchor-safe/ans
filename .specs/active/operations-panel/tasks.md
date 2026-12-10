# Read-only operations panel Tasks

## Phase Contract

Inputs: `spec.md`, UI/API module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: a task needs a backend contract change not in scope.

## Surface Map

| Surface | Tasks |
|---------|-------|
| ui/src/api.ts | T1.1 |
| ui/src/App.tsx, ui/src/components/Layout.tsx | T1.2 |
| ui/src/pages/Operations.tsx | T2.1, T2.2 |
| ui/src/pages/Operations.test.ts | T3.1 |
| docs, module context | T4.1 |
| validation | T5.1 |

## Implementation Context

- MVP Slice: read-only `/operations` using `/v1/cluster`, `/v1/keys/status`, `/readyz`, `/v1/backups/status`, `/v1/key-escrow/status`.
- Key Rules: no mutation controls; no fake per-node health; admin-only route.
- DEC-001: page label "Crow's Nest"; path `/operations`.
- DEC-002: no automatic polling; Refresh reloads all sources.
- DEC-003: backup/escrow remain on `/backups`; operations shows summaries and links.
- DEC-004: release remains 0.7.0.

## Phase 1: Client and routing

Goal: expose existing admin status data to the SPA.

- [x] T1.1 Add cluster, key-status and readiness DTOs/client methods without changing the backend. Touches: ui/src/api.ts
      Proof: code ui/src/api.ts
- [x] T1.2 Add the `/operations` admin route and sidebar/breadcrumb entry. Touches: ui/src/App.tsx, ui/src/components/Layout.tsx
      Proof: code ui/src/App.tsx

## Phase 2: Operations page

Goal: render cluster, keys, readiness and backup summaries.

- [x] T2.1 Build the Crow's Nest page with cluster/member, key, readiness, backup and escrow panels. Touches: ui/src/pages/Operations.tsx
      Proof: code ui/src/pages/Operations.tsx
- [x] T2.2 Handle loading, error, empty and refresh states; show degraded cluster state when no leader exists. Touches: ui/src/pages/Operations.tsx
      Proof: code ui/src/pages/Operations.tsx

## Phase 3: Tests

Goal: prove the admin view renders the operational facts.

- [x] T3.1 Cover cluster/leader/members, key IDs, readiness reason and non-admin redirect behavior. Touches: ui/src/pages/Operations.test.ts, ui/src/components/RequireAdmin.test.ts
      Proof: test ui/src/pages/Operations.test.ts

## Phase 4: Documentation

Goal: document the page and its read-only boundary.

- [x] T4.1 Update UI docs, UI module context and changelog. Touches: README.md, docs/ui.md, ui/module-context/context.md, ui/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/ui.md

## Phase 5: Validation and close

Goal: run the UI gate and finish the package.

- [x] T5.1 Run the production build, Vitest, and `speckeep check`. Touches: .specs/active/operations-panel/evidence.md, .specs/active/operations-panel/spec.md, .specs/active/operations-panel/tasks.md
      Proof: manual .specs/active/operations-panel/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T2.1, T2.2, T3.1
- AC-002 -> T1.1, T2.1, T3.1
- AC-003 -> T1.2, T2.1, T3.1

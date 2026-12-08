# Live UI refresh, search and pagination

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md
Baseline: worktree:609a2b94686acda3

## Goal

The UI reflects project and secret changes immediately after an in-app mutation,
and large project/secret lists are searchable and paginated without a reload.
Out: no server-side search/pagination or API contract change; no polling for
changes made outside the browser.

## Acceptance Criteria

- AC-001 Given the UI, When a project is created, Then the Projects page and the sidebar project list/count show it without F5.
- AC-002 Given a project, When a secret is created, saved or deleted, Then the secret list, project revision, field counts and sidebar counts update without F5.
- AC-003 Given many projects, When the user types in the project search, Then matching project cards are shown, the page resets to 1, and pagination moves through the filtered set.
- AC-004 Given many secrets, When the user filters secrets, Then only matching secrets are listed, the page resets to 1, and pagination moves through the filtered set.
- AC-005 Given empty results, one page or a page beyond the end, When rendered, Then counts are correct, controls are disabled or hidden, and no stale page is shown.
- AC-006 Given the UI suite, When the change is complete, Then `npm test`, `npm run build` and the existing Go suite still pass.

## Scope

- In: `ui`, `docs`, `README.md`
- Out: `internal/` API/store/CLI, server-side search or pagination, sidebar search, polling.

## Tasks

- [x] T1.1 Add a refresh bus, subscribe `useApi` to it, and call `invalidate()` after project/secret/identity mutations so every mounted list and counter refetches. — Touches: ui/src/refresh.ts, ui/src/refresh.test.ts, ui/src/hooks/useApi.ts, ui/src/hooks/useApi.test.ts, ui/src/pages/Projects.tsx, ui/src/pages/Project.tsx, ui/src/pages/Access.tsx
      Proof: test ui/src/hooks/useApi.test.ts refetches when invalidate runs
- [x] T1.2 Add a pure pagination helper and a shared pager control with correct counts and clamped pages. Touches: ui/src/pagination.ts, ui/src/pagination.test.ts, ui/src/components/Pager.tsx
      Proof: test ui/src/pagination.test.ts paginate
- [x] T1.3 Add case-insensitive project search, filtered counts and pagination to the Projects page; reset to page 1 on query change. Touches: ui/src/pages/Projects.tsx
      Proof: code ui/src/pages/Projects.tsx
- [x] T1.4 Add pagination to the existing secret filter, reset on filter/project change, and show a loading panel when the selected secret is being refetched. Touches: ui/src/pages/Project.tsx
      Proof: code ui/src/pages/Project.tsx
- [x] T1.5 Prove the behavior: unit tests for the refresh bus and pagination, then UI tests, typecheck/build and the Go suite. — Touches: ui/src/refresh.test.ts, ui/src/pagination.test.ts, ui/src/hooks/useApi.ts, ui/src/pages/Projects.tsx, ui/src/pages/Project.tsx, ui/module-context/context.md, ui/module-context/changelog/2026-12-08-164500-ui-reactivity-search-paging.md
      Proof: command exit=0 npm test -- --run

- [x] T1.6 Document search, pagination and live refresh in the UI docs and README. Touches: README.md, docs/ui.md
      Proof: docs docs/ui.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.3
- AC-002 -> T1.1, T1.4
- AC-003 -> T1.2, T1.3
- AC-004 -> T1.2, T1.4
- AC-005 -> T1.2
- AC-006 -> T1.5

# Harbor preloader and route transitions

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md
Baseline: worktree:dc802ed36efc3b79

## Goal

Make navigation and reveal feel deliberate: a thin route progress bar, a single
Harbor preloader for slow data loads, a soft page fade, a branded boot splash on
first load, and a fade/blur reveal-hide transition for secret values. One visual
preloader (the Harbor sign, no text), theme-aware and reduced-motion safe.
Out: no API, routing or data-loading changes; no new dependencies.

## Acceptance Criteria

- AC-001 Given a route change, When navigation starts, Then a 2px progress bar appears under the top edge and disappears without layout shift.
- AC-002 Given a route whose data is still loading after ~350ms, When the delay is exceeded, Then the Harbor preloader appears (sign only, no text) and hides when pending requests finish; fast loads never show it.
- AC-003 Given a top-level page change, When the page renders, Then the content fades in; switching between secrets in the same project does not remount or refetch the project.
- AC-004 Given a fresh page load, When the HTML paints before React, Then the Harbor boot splash shows and fades out after mount.
- AC-005 Given reduced motion, When any transition runs, Then the bar/overlay do not animate; the app remains usable.
- AC-006 Given the suite, When the card is complete, Then UI tests/build and the Go suite pass.
- AC-007 Given a secret detail, When Reveal is pressed, Then values fade/blur in; When Hide is pressed, Then values fade out before masking; a rapid Hide→Reveal cancels the pending mask.

## Scope

- In: `ui/src/progress.ts`, `ui/src/progress.test.ts`, `ui/src/hooks/useApi.ts`, `ui/src/components/RouteProgress.tsx`, `ui/src/components/RoutePreloader.tsx`, `ui/src/components/Layout.tsx`, `ui/src/components/SecretDetail.tsx`, `ui/src/index.css`, `ui/src/main.tsx`, `ui/index.html`, `ui/src/components/Brand.tsx`, `docs/ui.md`, `ui/module-context/context.md`, `ui/module-context/changelog/2026-12-08-182639-ui-preloader.md`
- Out: backend, data fetching strategy, router change, new dependencies.

## Tasks

- [x] T1.1 Add a pending-request store and have `useApi` report request start/end; cover increments and subscription. Touches: ui/src/progress.ts, ui/src/progress.test.ts, ui/src/hooks/useApi.ts
      Proof: test ui/src/progress.test.ts tracks concurrent requests
- [x] T1.2 Add the thin route progress bar and the delayed Harbor overlay; wire them to route changes and pending requests with a 350ms threshold and a minimum visible time. Touches: ui/src/components/RouteProgress.tsx, ui/src/components/RoutePreloader.tsx, ui/src/components/Layout.tsx, ui/src/index.css
      Proof: code ui/src/components/RoutePreloader.tsx
- [x] T1.3 Add the page fade without remounting project→secret transitions, plus the static Harbor boot splash removed after mount. Touches: ui/src/components/Layout.tsx, ui/src/index.css, ui/index.html, ui/src/main.tsx, ui/src/components/Brand.tsx
      Proof: code ui/index.html
- [x] T1.4 Document the three states (route bar, slow overlay, boot) and run UI/Go checks. Touches: docs/ui.md, ui/module-context/context.md, ui/module-context/changelog/2026-12-08-182639-ui-preloader.md, ui/src/components/RouteProgress.tsx, ui/src/components/RoutePreloader.tsx, ui/index.html
      Proof: command exit=0 npm test -- --run

- [x] T1.5 Animate secret reveal/hide with fade and blur, keep values until the hide animation ends, and cancel the mask on a quick re-reveal. Touches: ui/src/components/SecretDetail.tsx, ui/src/index.css
      Proof: code ui/src/components/SecretDetail.tsx

## Acceptance Coverage

- AC-001 -> T1.2
- AC-002 -> T1.1, T1.2
- AC-003 -> T1.3
- AC-004 -> T1.3
- AC-005 -> T1.2, T1.3
- AC-006 -> T1.4
- AC-007 -> T1.5

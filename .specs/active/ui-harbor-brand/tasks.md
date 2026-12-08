# Harbor Brand and Theme Layer Tasks

## Phase Contract

Inputs: `spec.md`, constitution, `ui/module-context/context.md`.
Outputs: Harbor component, favicon, light/dark theme tokens and toggle, brand buttons, tests and docs.
Stop if: the change would require a layout, font or navigation redesign.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `ui/src/components/Brand.tsx` | T1.1 |
| `ui/public/favicon.svg`, `ui/index.html` | T1.2 |
| `ui/src/theme.ts`, `ui/src/index.css`, `ui/src/main.tsx` | T1.3 |
| `ui/src/components/ThemeToggle.tsx`, `ui/src/components/icons.tsx` | T1.3, T2.1 |
| `ui/src/components/Layout.tsx` | T2.1 |
| `ui/src/pages/Login.tsx` | T2.2 |
| `ui/src/components/ui.tsx`, `ui/src/components/TokenPanel.tsx` | T2.3 |
| `ui/src/components/Brand.test.ts`, `ui/src/theme.test.ts`, `ui/handler_test.go` | T3.1 |
| `docs/ui.md`, `ui/module-context/context.md`, changelog | T3.2 |
| tests/build/visual | T3.3 |

## Implementation Context

- MVP Goal: Harbor mark in sidebar/login/favicon and a persisted light/dark switch with brand buttons.
- Acceptance Boundaries: AC-001 — AC-008.
- Key Rules:
  - Harbor C geometry: navy `#0B1424` badge, mint `#2DD4BF` mark, warm cream `#F4F2ED` on light.
  - Keep the current shell: no font, layout, navigation, list-view or toast changes.
  - All assets local; CSP unchanged.
- Decisions:
  - DEC-1: theme via `--color-*` overrides on `:root[data-theme="dark"]`; Tailwind utilities already read those variables.
  - DEC-2: `ui/src/theme.ts` owns the store; `initTheme()` runs in `main.tsx` before render; key `ans.theme`; saved choice wins over `prefers-color-scheme`.
  - DEC-3: sidebar stays dark in both themes, uses `HarborMark`; `HarborBadge` is for the light login surface and favicon.
  - DEC-4: `primary` becomes the brand accent button; migrate the six `variant="accent"` usages to `primary` and remove the duplicate variant.
- Data/Domain Invariants:
  - No external origin, font or script.
  - Theme choice is not a secret and may live in `localStorage`; tokens remain in `sessionStorage`.
  - Favicon links are relative so they resolve under `/ans/`.
- Contracts/Protocols:
  - `HarborBadge` / `HarborMark` accept `className`; meaningful placements get an accessible name, decorative ones are `aria-hidden`.
  - `useTheme()` returns `light | dark`; `toggleTheme()` persists and updates `data-theme` + `color-scheme`.
  - `ui/public/favicon.svg` is copied to `dist/favicon.svg`.
- Proof Signals: component/theme tests, favicon handler test, `npm test`, `npm run build`, `go test ./...`, built `index.html`, light/dark visual check.
- Out of Scope: fonts, command palette, project list view, toasts, sidebar redesign, palette beyond dark overrides.

## Phase 1: Foundation

Goal: define the mark, the theme store and the dark token layer before touching screens.

- [x] T1.1 Add `HarborBadge` and `HarborMark` SVG components with accessible names and no external references. Touches: ui/src/components/Brand.tsx
      Proof: test ui/src/components/Brand.test.ts Harbor brand
- [x] T1.2 Add the local favicon and link it relatively from the Vite entry HTML. Touches: ui/public/favicon.svg, ui/index.html
      Proof: code ui/public/favicon.svg
- [x] T1.3 Add light/dark `--color-*` tokens, the theme store with system fallback/persistence, `initTheme()` before render, and an accessible toggle component. Touches: ui/src/index.css, ui/src/theme.ts, ui/src/main.tsx, ui/src/components/ThemeToggle.tsx, ui/src/components/icons.tsx
      Proof: test ui/src/theme.test.ts theme store

## Phase 2: Integration

Goal: place the mark and theme controls in the existing shell without moving anything else.

- [x] T2.1 Replace the sidebar shield tile with the mint mark and add the theme toggle next to the user card, keeping the wordmark and `/projects` link. Touches: ui/src/components/Layout.tsx, ui/src/components/icons.tsx, ui/src/components/ThemeToggle.tsx
      Proof: code ui/src/components/Layout.tsx
- [x] T2.2 Add the Harbor badge and theme toggle above the login form; tokenise the page colours and keep the token flow unchanged. Touches: ui/src/pages/Login.tsx, ui/src/components/ThemeToggle.tsx, ui/src/components/Brand.tsx
      Proof: code ui/src/pages/Login.tsx
- [x] T2.3 Tokenise shared controls and make `primary` the brand accent (teal/mint); remove hardcoded `bg-white` and the duplicate `accent` variant. Touches: ui/src/components/ui.tsx, ui/src/components/TokenPanel.tsx, ui/src/pages/Access.tsx, ui/src/pages/Backups.tsx, ui/src/pages/Project.tsx, ui/src/pages/Projects.tsx, ui/src/components/SecretForm.tsx
      Proof: code ui/src/components/ui.tsx

## Phase 3: Validation and Documentation

Goal: prove both themes and the mark work, and record the contract.

- [x] T3.1 Add render tests for both brand variants, unit tests for theme default/toggle/persistence, and a base-path favicon handler case. Touches: ui/src/components/Brand.test.ts, ui/src/theme.test.ts, ui/handler_test.go
      Proof: test ui/handler_test.go TestBasePathServesFavicon
- [x] T3.2 Document the mark, theme toggle, system default, sidebar variant and favicon path. — Touches: docs/ui.md, ui/module-context/context.md, ui/module-context/changelog/2026-12-08-172041-ui-harbor-brand.md, .speckeep/changelog/2026-12-08-172041-ui-harbor-brand.md
      Proof: docs docs/ui.md
- [x] T3.3 Run UI tests, typecheck/build, Go tests and visual checks for light/dark login and sidebar; inspect the built favicon link. Touches: ui/index.html, ui/src/components/Brand.tsx, ui/src/components/Layout.tsx, ui/src/pages/Login.tsx, ui/src/index.css
      Proof: command exit=0 npm test -- --run

## Acceptance Coverage

- AC-001 -> T1.1, T2.1, T3.1
- AC-002 -> T1.1, T2.2, T3.1
- AC-003 -> T1.2, T3.1
- AC-004 -> T1.3, T3.1
- AC-005 -> T1.3, T2.1, T2.2, T2.3, T3.3
- AC-006 -> T2.3, T3.3
- AC-007 -> T2.1, T2.2, T2.3, T3.3
- AC-008 -> T1.1, T3.1

## Notes

- Harbor is the approved execution; do not introduce a second mark or new brand colour.
- Optical spacing adjustments for the mark stay within the current spacing scale and go in the changelog.
- Dark-mode values must keep AA contrast for body text and button labels; check the mint-on-navy pair specifically.

# Harbor Brand and Theme Layer

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md

## Scope Snapshot

- In scope: adopt the Harbor mark and add light/dark themes with brand-aligned buttons, keeping the current layout and typography.
- Out of scope: page/navigation redesign, new fonts, project list view, command palette, toasts.

## Goal

Make Anchor Safe recognisable and comfortable in both light and dark environments: the Harbor mark appears in the sidebar, login card and favicon; every screen switches between the warm light theme and the navy Harbor dark theme; primary buttons use the mark's teal/mint instead of generic ink.

## Primary User Flow

1. A person opens the login page, sees the Harbor badge and can switch light/dark there.
2. After login the sidebar shows the mint Harbor mark and the same theme toggle next to the user card.
3. The choice is remembered on the next visit; without a choice the UI follows `prefers-color-scheme`.
4. Every screen, dialog, input and button remains readable in both themes.

## User Stories

none

## MVP Slice

Harbor mark on login/sidebar/favicon plus a working light/dark switch and tokenised buttons. AC-001, AC-002, AC-004, AC-006.

## First Deployable Outcome

A reviewer can open `/` or `/ans/`, switch themes from login or sidebar, reload, and see the same theme with no layout change and no unreadable control.

## Scope

- Brand component and favicon.
- Theme token layer, theme store/toggle and dark palette.
- Shared button/input/surface tokens; login page tokenisation.
- Documentation and tests.

## Context

- The current logo is a generic shield; the approved concept is Dial Anchor in the Harbor execution.
- The sidebar is already navy in the light theme, so it keeps a constant dark surface and uses the mint mark; the navy badge is for light surfaces and the favicon.
- Tailwind v4 utilities already read `--color-*` variables, so dark mode can override those variables instead of rewriting classes.
- CSP forbids external origins; all brand assets and fonts (none new) stay local.

## Dependencies

none

## Requirements

- RQ-001 Add local `HarborBadge` and `HarborMark` components with accessible names and no external references.
- RQ-002 Use `HarborBadge` on login and `HarborMark` in the sidebar, keeping the existing wordmark, link and layout.
- RQ-003 Link a local SVG favicon relatively so it resolves as `/ans/favicon.svg` under a base path.
- RQ-004 Keep the current layout, palette, typography, cards, navigation, search, pagination and refresh behavior; no new fonts or runtime dependencies.
- RQ-005 Define light and dark values for every `--color-*` token, including surfaces, ink, muted text, lines, accent, status colours and shadows.
- RQ-006 Add a theme toggle on login and in the sidebar; persist the choice, default to `prefers-color-scheme`, and update the document attribute without a reload or flash.
- RQ-007 Primary buttons use the brand accent (teal in light, mint in dark) with readable on-accent text; secondary, ghost and danger buttons remain tokenised and legible in both themes.
- RQ-008 Remove light-only hardcoded colours from shared controls and the login page; keep the sidebar dark in both themes.
- RQ-009 Cover the brand, theme store and favicon behavior with tests, and document the theme and mark contract.

## Acceptance Criteria

### AC-001 Sidebar

- **Given** an authenticated session
- **When** the layout renders in either theme
- **Then** the sidebar shows the mint Harbor mark next to “Anchor Safe” and still links to `/projects`.
- Evidence: brand test plus visual check.

### AC-002 Login

- **Given** an unauthenticated visitor
- **When** the login page renders
- **Then** the Harbor badge appears above the title and the token form is unchanged apart from theme-aware styling.
- Evidence: brand test plus visual check.

### AC-003 Favicon under base path

- **Given** `basePath=/ans`
- **When** the browser loads `/ans/`
- **Then** the favicon request resolves to `/ans/favicon.svg` and the file is served.
- Evidence: built `index.html` inspection and UI handler test.

### AC-004 Theme choice

- **Given** no saved choice
- **When** the UI loads
- **Then** it follows `prefers-color-scheme`; toggling flips the theme, updates the document, persists, and survives reload.
- Evidence: theme unit tests.

### AC-005 Full theme coverage

- **Given** the dark theme
- **When** the user visits login, projects, a project/secret, access, audit and backups
- **Then** surfaces, text, lines, inputs, badges and dialogs are readable; no page stays light by accident.
- Evidence: tokenised controls plus visual checks.

### AC-006 Button brand colours

- **Given** either theme
- **When** a primary action renders
- **Then** it uses the brand accent (teal/mint) with readable text; secondary, ghost and danger remain distinguishable.
- Evidence: component review and visual check.

### AC-007 No design or behavior regression

- **Given** the existing UI
- **When** the brand and theme layer is applied
- **Then** layout, typography, search, pagination and refresh behavior are unchanged.
- Evidence: `npm test`, `npm run build`, `go test ./...` and a diff review.

### AC-008 Local-only assets

- **Given** the runtime CSP
- **When** the brand renders
- **Then** no external font, image or script is requested.
- Evidence: component test asserting no `http` reference; CSP unchanged.

## Assumptions

- Harbor C is the chosen execution; no further logo exploration is needed.
- “Keep the design as it was” preserves the current shell and component styling; only brand placements, theme tokens and button colours change.
- The saved theme wins over the system preference; the sidebar stays dark in both themes.
- No new fonts: the distinctive feel comes from the mark and colour system.

## Open Questions

none

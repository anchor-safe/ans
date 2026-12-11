# Local users and password login Tasks

## Phase Contract

Inputs: `spec.md`, API/UI/Helm/CLI module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: a password or session token could reach logs, backup or a response more than once.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/authn (new), internal/authz | T1.1, T1.2 |
| internal/store/bbolt, internal/store/raft, internal/store/storetest | T1.2, T1.3 |
| internal/backup, internal/store/bbolt/export.go, internal/store/raft/snapshot.go | T1.4 |
| internal/api/auth.go, auth_password.go, users.go, router.go | T2.1, T2.2, T2.3, T2.4 |
| internal/config, cmd/ans-backend/main.go | T2.3 |
| ui/src/pages/Login.tsx, Password.tsx, Access.tsx, api.ts, App.tsx | T3.1, T3.2 |
| deploy/helm, test/helm | T4.1 |
| docs, module contexts, changelogs, REPOSITORY_MAP.md | T4.2 |
| gates, live k3s smoke | T4.3 |

## Implementation Context

- MVP Slice: local users + password login + admin UI + backup, token transport unchanged.
- Acceptance Boundaries: AC-001..AC-010.
- Key Rules: one user ↔ one identity; temp password shown once; sessions are hashes only; sessions never enter backups; CLI stays token-only.
- Data/Domain Invariants: usernames unique case-insensitively; disabled/locked users cannot log in; session must match user epoch and identity; identity kind `user` never authenticates by token hash.
- Contracts/Protocols: `/v1/auth/methods`, `/v1/auth/login`, `/v1/auth/logout`, `/v1/auth/password`, `/v1/users*`; Argon2id hash encoding; session TTL 12h default.
- Proof Signals: Go race tests, store contract suite, API tests, backup/restore test, Vitest, Helm render, live k3s login.
- Out of Scope: OIDC/LDAP/import, MFA, cookies/CSRF, CLI login, multiple identities per user.
- DEC-001: password auth mints ordinary bearer tokens; no second transport.
- DEC-002: a user identity is `kind=user` with an empty token hash; existing identities default to `kind=token`.
- DEC-003: password auth is disabled by default and enabled per install; the production example enables it.
- DEC-004: sessions are replicated for HA but excluded from backup documents.
- DEC-005: external issuer/subject fields are stored but unused until OIDC.

## Phase 1: Domain and storage

Goal: users, sessions and user-kind identities persist safely in every store.

- [x] T1.1 Add the `internal/authn` package: User/Session types, Argon2id encode/verify, password policy, lockout helpers and unit tests. Touches: internal/authn/authn.go, internal/authn/password.go, internal/authn/password_test.go, internal/authn/module-context/context.md
      Proof: test internal/authn/password_test.go
- [x] T1.2 Add identity kind and optional token hash: `authz.Identity.Kind`, validation, token lookup skip, user-kind rotate/delete rules; update bbolt/raft/backup validation and identity tests. Touches: internal/authz/authz.go, internal/authz/store.go, internal/authz/authz_test.go, internal/api/identities.go, internal/store/bbolt/identity.go, internal/store/raft/identity.go, internal/backup/document.go
      Proof: test internal/authz/authz_test.go
- [x] T1.3 Persist users and sessions in bbolt and Raft: buckets, unique username index, 1:1 identity index, session hash + per-user index, FSM commands, snapshot/export, storetest memory; add a store contract suite. Touches: internal/store/bbolt/users.go, internal/store/raft/users.go, internal/store/raft/fsm.go, internal/store/raft/store.go, internal/store/raft/snapshot.go, internal/store/storetest/storetest.go, internal/authn/storetest/storetest.go
      Proof: test internal/store/bbolt/users_test.go
- [x] T1.4 Include users in backup documents, exclude sessions, allow old backups without users; update export/import and restore tests. Touches: internal/backup/document.go, internal/backup/document_test.go, internal/store/bbolt/export.go, internal/store/raft/snapshot.go, internal/restore/restore.go, test/restore/restore_test.go
      Proof: test internal/store/bbolt/export_test.go

## Phase 2: API and auth

Goal: password login, session authentication and admin user management.

- [x] T2.1 Add public auth routes and session auth: methods, login, logout, self password change; must-change gate; rate limit, lockout, generic errors, audit; session resolution in the bearer middleware. Touches: internal/api/router.go, internal/api/auth.go, internal/api/auth_password.go, internal/api/auth_password_test.go, internal/api/api_test.go
      Proof: test internal/api/auth_password_test.go
- [x] T2.2 Add admin user routes: list/create with inline or existing identity, reset, enable/disable, revoke sessions; enforce 1:1 and block linked identity deletion. Touches: internal/api/users.go, internal/api/auth_password_test.go, internal/api/identities.go, internal/api/identities_test.go
      Proof: test internal/api/auth_password_test.go
- [x] T2.3 Wire config and options: `auth.password.enabled`, session TTL, lockout settings; extend `/v1/me`; wire in `ans-backend`. Touches: internal/config/config.go, internal/config/config_test.go, cmd/ans-backend/main.go, internal/api/me.go, internal/api/api_test.go
      Proof: code cmd/ans-backend/main.go
- [x] T2.4 Retry the local session lookup for a bounded window when a replica has not applied a fresh login yet; keep invalid tokens failing after the window. Touches: internal/api/auth.go, internal/api/auth_password_test.go
      Proof: test internal/api/auth_password_test.go

## Phase 3: UI

Goal: people can log in with password, and admins manage users.

- [x] T3.1 Add Token/Login tabs, password login, forced password-change route and session handling. Touches: ui/src/pages/Login.tsx, ui/src/pages/Password.tsx, ui/src/pages/Login.test.ts, ui/src/pages/Password.test.ts, ui/src/api.ts, ui/src/auth.ts, ui/src/App.tsx
      Proof: test ui/src/pages/Login.test.ts
- [x] T3.2 Add the Users tab to Access: create (new/linked identity), one-time temporary password dialog, reset, disable/enable, revoke sessions; show identity kind and guard linked deletion. Touches: ui/src/pages/Access.tsx, ui/src/pages/Access.test.ts, ui/src/components/UsersPanel.tsx, ui/src/components/TempPasswordDialog.tsx, ui/src/components/TokenDialog.tsx, ui/src/api.ts
      Proof: test ui/src/components/UsersPanel.test.ts

## Phase 4: Config, docs and proof

Goal: the feature is configurable, documented and proven on the real cluster.

- [x] T4.1 Add Helm values/env wiring and a render test; enable password auth in the production example. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml, deploy/helm/values-production.example.yaml, test/helm/auth-password-render.sh, Makefile, .github/workflows/ci.yml
      Proof: test test/helm/auth-password-render.sh
- [x] T4.2 Document password auth, sessions, lifecycle, threat limits and future OIDC mapping; add the authn module context, update contexts and changelog fragments, update REPOSITORY_MAP. Touches: docs/auth.md, docs/runbook.md, docs/production.md, README.md, internal/module-context/context.md, internal/api/module-context/context.md, ui/module-context/context.md, deploy/helm/module-context/context.md, internal/authn/module-context/context.md, REPOSITORY_MAP.md, internal/api/module-context/changelog/, internal/authn/module-context/changelog/, internal/store/module-context/changelog/, ui/module-context/changelog/, deploy/helm/module-context/changelog/, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/auth.md
- [x] T4.3 Run all gates and a live k3s smoke: create user, first login, forced change, read a secret, reset, disable, token login regression; save evidence. Touches: .specs/archived/2026-12-11/local-user-login/evidence.md, .specs/archived/2026-12-11/local-user-login/live-smoke.log
      Proof: manual .specs/archived/2026-12-11/local-user-login/live-smoke.log

## Acceptance Coverage

- AC-001 -> T1.2
- AC-002 -> T2.1
- AC-003 -> T1.1, T2.1
- AC-004 -> T1.3, T2.1
- AC-005 -> T2.1, T3.1
- AC-006 -> T2.2, T3.2
- AC-007 -> T3.1, T3.2
- AC-008 -> T1.4
- AC-009 -> T4.1
- AC-010 -> T2.3, T4.3
- AC-011 -> T2.4

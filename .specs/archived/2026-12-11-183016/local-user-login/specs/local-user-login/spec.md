# Local users and password login

## Context

Context: `.speckeep/constitution.summary.md`, `REPOSITORY_MAP.md`, and the
`internal/api`, `ui`, `deploy/helm` and `cmd` module contexts.

## Scope Snapshot

- In scope: local user records linked one-to-one to an identity, Argon2id password login that issues a normal short-lived ans token, admin user management in the UI, password change/reset/disable, audit and backup of users.
- Out of scope: OIDC/LDAP login, Keycloak/AD import or sync, MFA/TOTP, browser cookies/CSRF sessions, CLI password login, multiple identities per user.

## Goal

A person can sign in to the UI with either a token or a username/password, while every request still uses a bearer token. Admins create users, link each to exactly one identity, hand over a one-time temporary password, and manage reset/disable from the Access page. Existing token identities and the CLI/Argo plugin keep working unchanged.

## Requirements

- RQ-001 `authz.Identity` gains `Kind` (`token` default, `user`); user identities have no token hash and are skipped by token lookup.
- RQ-002 A user stores username (unique, case-insensitive), identity ID (1:1), Argon2id hash, disabled, must-change, failed attempts, locked-until, last login, created/updated, source (`local` default) and reserved external issuer/subject fields.
- RQ-003 `POST /v1/auth/login` verifies username/password and returns a bearer token plus expiry and `must_change_password`; unknown user and wrong password share one generic response.
- RQ-004 A login token is a hash-only session bound to user + identity + epoch, TTL 12h; logout, disable, password change/reset revoke it.
- RQ-005 Admins can list/create users, create or link exactly one identity, reset a password, enable/disable and revoke sessions; a temporary password is generated and returned once, never retrievable later.
- RQ-006 A user with `must_change_password` can only change the password or log out; changing it revokes other sessions and returns a fresh token. Password policy: 12–1024 bytes.
- RQ-007 Password verification uses Argon2id with per-user salt, constant-time compare, a dummy hash for unknown users, bounded concurrent hashes, per-user lockout and per-IP rate limiting; audit records login success/failure and user changes without passwords.
- RQ-008 Users are included in backup/restore; session tokens are excluded. Old backups without users restore with no users.
- RQ-009 Helm/config expose `auth.password.enabled` (default false), session TTL, lockout threshold/window; when disabled the login route and UI tab are absent and token login is unchanged.
- RQ-010 User records reserve `source`, `external_issuer` and `external_subject` for a future OIDC/AD mapping; no import or external login ships in this package.
- RQ-011 CLI, client and Argo plugin remain token-only; no new CLI login command.
- RQ-012 Unit, store-contract, API, backup and UI tests cover the new paths; module contexts and docs are updated.
- RQ-013 A session minted by login authenticates on a replica that has not yet applied the session entry: authentication retries a bounded local lookup before returning 401, while invalid tokens still fail.

## Non-Goals

- MFA, OIDC, LDAP, SCIM or Keycloak/AD import.
- Cookie sessions, CSRF tokens or a browser refresh flow.
- Self-service password reset by email.
- Multiple identities per user or per-field roles.

## Acceptance Criteria

### AC-001 Identity kinds

- **Given** a user-linked identity, **When** it is stored and listed, **Then** it has kind `user`, no token hash and cannot be used as a bearer token; token identities are unchanged.
- Evidence: `internal/authz/authz_test.go`, store contract tests.

### AC-002 Password login

- **Given** an enabled user with a known password, **When** `POST /v1/auth/login` runs, **Then** it returns a token that authenticates as the linked identity with the same bindings.
- Evidence: `internal/api/auth_password_test.go`.

### AC-003 Generic failure and lockout

- **Given** a wrong password or unknown username, **When** login runs, **Then** the response is identical; after the configured failures the user is locked for the window across replicas.
- Evidence: `internal/authn/*_test.go`, `internal/api/auth_password_test.go`.

### AC-004 Session lifecycle

- **Given** a login token, **When** the user logs out, is disabled, or changes/resets the password, **Then** the token stops authenticating; other sessions are revoked on password change/reset/disable.
- Evidence: `internal/api/auth_password_test.go`, store contract tests.

### AC-005 Forced password change

- **Given** a temporary password, **When** the user logs in, **Then** only password change and logout are allowed until the password is changed; the response then carries a fresh token.
- Evidence: `internal/api/auth_password_test.go`.

### AC-006 Admin user management

- **Given** an admin, **When** they create a user with a new or existing identity, **Then** a one-time temporary password is returned, the identity is linked 1:1, and reset/disable/revoke work; a linked identity cannot be deleted.
- Evidence: `internal/api/users_test.go`, `ui/src/pages/Access.test.ts`.

### AC-007 UI login

- **Given** password auth enabled, **When** the login page loads, **Then** it offers Token and Login tabs and the Users admin tab; when disabled, only Token is shown.
- Evidence: `ui/src/pages/Login.test.ts`, `ui/src/pages/Access.test.ts`.

### AC-008 Backup and restore

- **Given** a backup with users, **When** it is restored, **Then** users and password hashes are present and can log in; session tokens are not restored.
- Evidence: `internal/backup/document_test.go`, `test/restore/restore_test.go`.

### AC-009 Config and rollout

- **Given** `auth.password.enabled=false`, **When** the chart renders, **Then** the backend gets no password-auth flag and login is disabled; enabling it wires the flag and TTL.
- Evidence: `test/helm/auth-password-render.sh`.

### AC-010 Regression

- **Given** existing token identities, **When** this ships, **Then** token auth, RBAC, CLI, plugin and backups without users behave as before.
- Evidence: `make verify`, `internal/api/api_test.go`.

### AC-011 Fresh-session replication lag

- **Given** a login whose session entry has not reached this replica, **When** the new token is used, **Then** authentication retries the local lookup for a bounded window and succeeds; a genuinely invalid token still returns 401 after the window.
- Evidence: `internal/api/auth_password_test.go`.

## Assumptions

- One user maps to exactly one identity; the identity owns all bindings.
- Temporary passwords are handed over out of band; there is no email delivery.
- Password auth is opt-in and documented as weaker than OIDC/MFA.

## Open Questions

- none

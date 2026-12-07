# Anchor Safe: Scoped Token Authorization

## Scope Snapshot

- In scope: multiple identities with per-project roles, enforced by the backend on every API call, plus token management through the API and CLI.
- Out of scope: OIDC/SSO, groups, per-field permissions, the web UI, token expiry automation.

## Goal

Today every caller holds one token and sees every secret. After this feature, the operator keeps a root credential and issues scoped tokens: a viewer sees and reveals only the projects assigned to them, an editor can also write and delete, and only admins manage identities. The UI can later reflect these rights, but the backend is the boundary.

## Primary User Flow

1. Starting point: the operator holds the configured root token, which is a global admin.
2. They create a token for a teammate with `viewer` on `payments` and give the secret to that person once.
3. The teammate lists projects and sees only `payments`; an attempt to read `billing` is denied by the backend.
4. Outcome: every endpoint enforces the binding, and audit events name the identity.
5. Failure path: an unknown or revoked token gets 401; a known token without the required role gets 403 with a clear code; the root credential cannot be locked out.

## User Stories

- P1 Story: as the operator, I issue a scoped token so a teammate cannot see other teams' secrets.
- P1 Story: as a viewer, I cannot write or delete secrets even if I call the API directly.
- P2 Story: as the operator, I revoke a token and it stops working immediately on every node.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-003`, `AC-006`, `AC-007` first: root credential, rejection of unknown tokens, viewer scope, token creation and revocation.

## First Deployable Outcome

With the existing root token the operator creates a viewer token via the API or CLI, points the CLI at it, and observes that only the bound project is visible.

## Scope

- Identity model: root credential plus scoped identities with per-project roles and optional global admin.
- Enforcement on list, reveal, write, delete, resolve, cluster status and identity management.
- Token lifecycle: create, list metadata, update bindings, revoke.
- Replicated identity state that survives restart and node loss.
- CLI commands for token administration.
- Audit events that carry the identity, never the token.

## Context

- The current API authenticates one shared bearer token; every endpoint trusts it with full access.
- The constitution commits to a single-tenant deployment; this feature adds identities inside that tenant, not multi-tenancy across tenants.
- The secret store is replicated with Raft; authorization state must be replicated the same way or a failover would change who can read what.
- The Argo CD plugin and the CLI keep working with the root token; scoped service tokens are recommended but not mandatory in this step.

## Dependencies

- Cross-spec: `secret-core` for the API contract and audit events; `raft-ha` for replicated state and leadership.
- No external identity provider.

## Requirements

- RQ-001 The configured token is the root credential: it always authenticates as a global admin and cannot be revoked through the API.
- RQ-002 Every other caller authenticates with a scoped token that maps to a replicated identity record.
- RQ-003 An identity has a name, an optional global admin flag, and zero or more project bindings with role `viewer` or `editor`.
- RQ-004 Missing or unknown tokens are rejected with 401; health endpoints stay unauthenticated.
- RQ-005 `viewer` may list bound projects, read project metadata and reveal field values.
- RQ-006 `editor` may do everything a viewer can plus create, replace and delete fields in bound projects.
- RQ-007 `admin` may do everything in every project and manage identities.
- RQ-008 A project without a binding is invisible to non-admins: it is absent from the list and every direct access is denied.
- RQ-009 Batch resolve is all-or-nothing under authorization: if any reference is not readable, the response is 403, lists the forbidden references and contains no values.
- RQ-010 Creating an identity returns its token secret exactly once; no endpoint ever returns the token or its hash afterwards.
- RQ-011 Revoking or updating an identity takes effect immediately for every subsequent request on every node.
- RQ-012 Identity and binding state is replicated and survives restart, snapshot restore and leader failover.
- RQ-013 `/v1/me` reports the caller's name, root/admin flags and bindings so clients can render accordingly.
- RQ-014 Every authorization decision is audited with the identity name and the outcome; tokens and values never appear in audit output.
- RQ-015 The CLI can create, list and revoke identities for an admin caller.
- RQ-016 Existing clients that use the root token keep full access; no existing endpoint changes its request or response shape.

## Non-Goals

- OIDC, SSO, groups or directory integration.
- Multi-tenancy across clusters or teams outside one installation.
- Per-field or per-key permissions.
- Approval workflows, time-limited tokens or automatic rotation.
- MFA or password storage.
- A web UI; the UI feature consumes `/v1/me` later.
- Audit export or SIEM integration.

## Acceptance Criteria

### AC-001 Root credential is a non-revocable admin

- Why this matters: the operator must never lock themselves out.
- **Given** a backend configured with the root token and an empty identity registry
- **When** the root token calls any endpoint, including identity management
- **Then** it is treated as a global admin, and no API call can revoke it
- Evidence: a successful admin call and a rejected attempt to delete the root identity.

### AC-002 Unknown tokens are rejected

- Why this matters: a revoked or guessed token must not fall back to anything.
- **Given** a running backend
- **When** a request arrives with no token, a malformed token or a revoked token
- **Then** it returns 401 with no data, while `/healthz` and `/readyz` still answer
- Evidence: status codes and empty bodies.

### AC-003 Viewer scope

- Why this matters: this is the core of "not everyone sees every secret".
- **Given** a viewer token bound to `payments` only
- **When** it lists projects, reads `payments` and attempts `billing` or a write
- **Then** the list contains only `payments`, the read succeeds, `billing` is 403, and the write is 403
- Evidence: response bodies and status codes for each call.

### AC-004 Editor scope

- Why this matters: teammates need to rotate credentials without admin rights.
- **Given** an editor token bound to `payments`
- **When** it creates, replaces and deletes fields in `payments` and attempts `billing`
- **Then** the writes succeed, the revision advances, and `billing` is 403
- Evidence: the CLI transcript and audit lines.

### AC-005 Admin identity scope

- Why this matters: delegated administration must not require the root token.
- **Given** a scoped identity with the global admin flag
- **When** it lists projects, reads any project and manages identities
- **Then** all operations succeed exactly like the root credential, except that it can be revoked
- Evidence: the same calls under both credentials.

### AC-006 Token secret is shown once

- Why this matters: a retrievable token is a leaked token.
- **Given** an admin creates an identity named `alice`
- **When** the creation response and a later listing are inspected
- **Then** the secret appears only in the creation response; the listing exposes only the name, id, flags and bindings
- Evidence: the two responses.

### AC-007 Revocation is immediate and global

- Why this matters: removing access must not depend on a restart.
- **Given** an active scoped token on a three-node cluster
- **When** an admin revokes it
- **Then** the next request with that token is 401 on every node, including after a leader change
- Evidence: requests routed to each node before and after revocation.

### AC-008 Resolve is all-or-nothing under authorization

- Why this matters: a partial render must never deploy a value the caller may not read.
- **Given** a token bound to `payments` only
- **When** it resolves one `payments` reference and one `billing` reference in one request
- **Then** the response is 403, lists the forbidden reference and contains no values
- Evidence: the response body and status.

### AC-009 `/v1/me` reports effective access

- Why this matters: the UI and CLI need to know what the caller may do.
- **Given** each kind of credential: root, scoped viewer, scoped admin
- **When** `/v1/me` is called
- **Then** it returns the name, root flag, admin flag and bindings without any secret material
- Evidence: three response bodies.

### AC-010 Audit carries the identity

- Why this matters: access must be attributable.
- **Given** successful and denied operations by two different identities
- **When** the audit stream is inspected
- **Then** each event names the identity and the decision, and contains neither the token nor a value
- Evidence: audit lines for allow and deny cases.

### AC-011 CLI administration

- Why this matters: routine token work must not require curl.
- **Given** the root token
- **When** the operator runs the token create, list and revoke commands
- **Then** the created token authenticates with the requested bindings and the revoked one stops working
- Evidence: a CLI transcript including a call with the new token.

### AC-012 Authorization survives restart and failover

- Why this matters: Raft failover must not change who can read what.
- **Given** an identity created before a leader change and a second one revoked before it
- **When** the leader is replaced and the backend restarts
- **Then** the first token still works with the same bindings and the second stays revoked
- Evidence: calls after failover and after a restart.

### AC-013 Existing clients keep working

- Why this matters: the CLI and the Argo plugin are already deployed.
- **Given** the existing root token and an application using the plugin
- **When** the authorization feature is enabled
- **Then** the existing CLI commands, API tests and plugin resolution behave exactly as before
- Evidence: the existing test suites and a plugin render.

## Assumptions

- One installation serves one organization; identities are labels inside that tenant.
- Tokens are opaque random secrets, shown once and stored only as hashes.
- Roles are coarse: per-project `viewer`/`editor`, plus a global admin flag.
- Authorization state is not secret; it is replicated like project names, while token material is stored hashed.
- The root credential lives in configuration and is rotated by the operator, not through the API.
- A service token for the Argo plugin is an ordinary identity, not a separate type.
- An identity may exist with no bindings; it then sees nothing.

## Success Criteria

- SC-001 A scoped viewer token applied to the full API surface can read only its bound projects, verified by a scripted sweep of every endpoint.
- SC-002 Authorization checks add under 1 ms per request on the existing local test suite.
- SC-003 No endpoint response or audit line contains a token secret or a token hash.

## Edge Cases

- Token with surrounding whitespace: trimmed before comparison.
- Two identities with the same name: allowed, ids differ; names are labels, not credentials.
- A binding to a project that does not exist yet: harmless; it applies when the project is created.
- Revoking the identity that is currently making the request: the response completes, subsequent calls are 401.
- Deleting a field or project while a request is in flight: normal not-found handling, no privilege change.
- Cluster without quorum: authorization reads fail closed with 503; nobody is granted access implicitly.
- Empty bindings and no admin flag: the token authenticates but sees an empty project list.
- Root token changed in configuration: the previous root stops authenticating; scoped identities are unaffected.

## Open Questions

- none

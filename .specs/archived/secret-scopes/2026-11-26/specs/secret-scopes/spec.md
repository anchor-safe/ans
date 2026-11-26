# Anchor Safe: Project → Secret → Field

## Scope Snapshot

- In scope: a three-level model (project → secret → field), resolution by `<ans:<project>/<secret>#<field>>`, project/secret CRUD, and authorization at project or secret scope.
- Out of scope: per-field permissions, migration from the old schema, project/secret rename, value history, OIDC/SSO.

## Goal

A secret becomes a named object with several fields, which is how operators already think about a database credential or a TLS bundle. Teams get one permission boundary per project or per secret, the UI edits and reveals a secret as a whole (JSON import/export or field rows), and GitOps manifests resolve `<ans:<project>/<secret>#<field>>` with the backend still enforcing every read.

## Primary User Flow

1. Starting point: an admin has created a project and issued scoped tokens, or holds the root token.
2. The editor opens the project, creates a secret, and either adds fields one by one or pastes a JSON object; the UI saves the secret atomically.
3. A viewer opens the same project, sees only the secrets their bindings allow, and reveals a secret to see all of its fields at once.
4. A manifest references `ans:payments/database#password`; the resolver substitutes the value or fails the render.
5. Failure path: a forbidden secret fails resolution all-or-nothing, an unknown secret returns 404, and a schema-1 store returns `schema_unsupported`.

## User Stories

- P1 Story: as an editor, I create a `database` secret with `host`, `port` and `password` and reveal the whole secret later.
- P1 Story: as a viewer bound to `payments/database`, I see only that secret in `payments` and cannot open the others.
- P1 Story: as an admin, I grant access on a project or on one secret without splitting the project.
- P1 Story: as a GitOps engineer, I resolve `ans:payments/database#password` and get a render failure when I lack access.
- P2 Story: as an operator, I import a JSON blob into a secret and export it back without retyping fields.

## MVP Slice

Deliver the model, storage, API, resolver, ACL and CLI first (`AC-001`..`AC-011`), then the UI screens (`AC-012`..`AC-015`), then the hard-break and documentation work (`AC-016`..`AC-018`). The first demonstrable outcome is a refreshed store where the CLI creates a project and secret, `ans resolve` substitutes the new path, and a secret-only token cannot read a sibling secret.

## First Deployable Outcome

A fresh single-node backend accepts `ans project create payments`, `ans set payments/database#password`, resolves the same reference, and rejects both the old `ans:payments#password` syntax and a schema-1 data directory with a clear error.

## Scope

- Storage document schema 2: a project document holds `secrets`, each with its own revision and a map of fields.
- Resolution grammar `<ans:<project>/<secret>#<field>>` (bare `ans:` remains an inline alias) with the existing operations, and annotation-scoped `<secret#field>` tokens.
- Project and secret lifecycle: explicit create, read, atomic replace, delete.
- ACL scopes: `project` and `project/secret`, roles `viewer` and `editor`.
- Filtered project reads: secret metadata and field names may be visible, values only through a secret reveal.
- UI: projects, secrets, a secret editor with a Fields/JSON toggle, one reveal per secret, and an Access screen with project/secret scopes.
- CLI: composite references, `secrets`/`fields` listing, project/secret commands, token bindings.
- Hard break: no legacy syntax, no `/fields` routes, no schema-1 reads.
- Constitution amendment for the new hierarchy and scoped roles.

## Context

- The current model is project → field; a field is the value. The new model treats that value as a field inside a named secret, so existing data has no direct representation.
- The user chose a hard break with a fresh store: no compatibility layer and no in-place migration.
- The placeholder grammar and the API are public contracts; this feature deliberately changes both, so the constitution must be amended and the docs must announce the break.
- The UI is the embedded React app; the backend remains the authorization boundary and the only key holder.
- Argo CD, the CMP plugin and the filter consume the resolver grammar; they must move together.
- The project is pre-release; `/v1` keeps its prefix while its semantics change.

## Dependencies

- `authz` (scoped identities, token hashing, `/v1/me`) and its replicated store.
- `secret-core` (encrypted documents, revisions, AAD) and `raft-ha` (FSM, snapshots, forwarding).
- `resolve` and `test/filter` (grammar, operations, annotation scope, golden files).
- The embedded UI (`ui/`) and the CLI (`cmd/ans`).
- `docs/argo.md`, `docs/auth.md`, `docs/runbook.md`, `README.md` and the Helm chart examples.

## Requirements

- RQ-001 A project document stores named secrets; each secret stores named fields with string values, and the document schema is 2.
- RQ-002 A reference is written `<ans:<project>/<secret>#<field>[|<op>...]>`; the bare `ans:` form is accepted as an inline alias. Names use the existing identifier rules and `/` or `#` may not appear in a name.
- RQ-003 In a document annotated with `anchor-safe.github.io/project`, the short form `<secret#field>[|<op>...]` resolves against that project; other angle-bracket text is untouched.
- RQ-004 An admin creates an empty project and deletes a project with all its secrets; both actions are audited and confined to admins.
- RQ-005 A project editor or a secret editor creates and deletes a secret; a secret has an independent revision and may be empty.
- RQ-006 `GET /v1/projects` and `GET /v1/projects/{project}` return only secrets the caller may view and never return field values.
- RQ-007 `GET /v1/projects/{project}/secrets/{secret}` returns all fields and values of one visible secret and records one reveal event for the whole secret.
- RQ-008 `PUT /v1/projects/{project}/secrets/{secret}` atomically replaces all fields of a secret, creating it if needed, and increments the project and secret revisions once.
- RQ-009 A binding is either `project` or `project/secret`; the effective role is the maximum of the two grants, and deny by default applies everywhere.
- RQ-010 Resolve is all-or-nothing: if any reference is forbidden or missing, no values are returned and the response names every offending reference.
- RQ-011 The CLI accepts `project/secret#field` for set/get/delete, lists secrets and fields, and creates/deletes projects and secrets.
- RQ-012 The UI lists projects, lets an admin create one, and shows loading, empty and error states.
- RQ-013 The UI edits a secret as a whole: one masked card, one reveal, field rows or JSON import/export, and one atomic save.
- RQ-014 The Access screen manages identities with project or secret scopes and shows the one-time token.
- RQ-015 Secret values never reach browser storage, the URL, history, the console, a project listing payload or an audit event.
- RQ-016 The old grammar, the old `/fields` routes and schema-1 documents are rejected with actionable errors; the runbook explains the fresh-store requirement.
- RQ-017 Argo, Helm and filter documentation and golden files use the new grammar and the annotation-scoped short form.
- RQ-018 Every project, secret and field operation emits an audit event with project, secret, field names and decision, and never with a value.

## Non-Goals

- Per-field permissions; access stops at the secret.
- Migrating schema-1 data or keeping `ans:project#field` working.
- Renaming projects, secrets or fields.
- Value history, revisions UI, compare/rollback, approvals.
- Secret generation, bulk import of many secrets, or project export/import.
- OIDC, SSO, groups, or per-user accounts.
- Changing encryption, key custody or Raft topology.

## Acceptance Criteria

### AC-001 Schema 2 document

- Why this matters: the hierarchy has to survive a restart and replication.
- **Given** a fresh store and an admin token
- **When** the admin creates `payments` and an editor saves secret `database` with two fields
- **Then** `GET /v1/projects/payments/secrets/database` returns both fields, the stored document has schema 2 with `secrets.database.fields`, and a schema-1 document is rejected with `schema_unsupported`
- Evidence: API responses, the decrypted store test and the error body.

### AC-002 Resolution grammar

- Why this matters: manifests are the primary consumer.
- **Given** a manifest containing `<ans:payments/database#password>`, a chained operation and an escaped reference
- **When** the user runs `ans resolve`
- **Then** the value and the operation result are substituted, the escaped text stays literal, and both `ans:payments#password` and an unclosed `<ans:...` fail with a parse error
- Evidence: CLI output and resolver unit tests.

### AC-003 Annotation scope

- Why this matters: Helm and Kustomize renderers need short tokens.
- **Given** two documents, only one annotated with the project
- **When** both contain `<database#password>`
- **Then** the annotated document is substituted, the other document is untouched, and an unknown secret fails the render
- Evidence: filter golden files and the rendered YAML.

### AC-004 Project lifecycle

- Why this matters: access is granted before secrets exist.
- **Given** an admin and a scoped editor
- **When** the admin creates `payments`, the editor tries to create it, and the admin deletes it
- **Then** the admin gets 201 with revision 1, the editor gets 403, the duplicate create gets 409, and delete removes the project and its secrets with an audit event
- Evidence: API status codes, project list before/after and audit lines.

### AC-005 Secret lifecycle

- Why this matters: a secret is the unit shared with teammates.
- **Given** a project and an editor
- **When** the editor creates an empty secret, writes fields, and deletes it; a viewer attempts the same writes
- **Then** the editor sees revisions advance, the viewer gets 403, and a duplicate name gets 409
- Evidence: API responses and audit events.

### AC-006 Filtered project reads

- Why this matters: a secret-only binding must not leak siblings.
- **Given** alice with `payments:viewer`, bob with `payments/database:viewer`, carol with no binding
- **When** each calls `GET /v1/projects/payments`
- **Then** alice sees all secrets, bob sees only `database`, carol gets 403, and no response contains a field value
- Evidence: three response bodies and a JSON assertion for the absence of values.

### AC-007 Secret reveal

- Why this matters: the UI reveals one whole secret, not fields one by one.
- **Given** a secret with three fields and a viewer
- **When** the viewer calls `GET /v1/projects/payments/secrets/database`
- **Then** all values are returned once and the audit has one `reveal_secret` event with the caller, project, secret and field names
- Evidence: response body and audit line without values.

### AC-008 Atomic secret write

- Why this matters: JSON import and field edits must not half-apply.
- **Given** a secret with two fields and its current revision
- **When** an editor saves three fields, then saves `{}`, and another writer saves concurrently from the old revision
- **Then** the first save replaces the set and advances each revision once, the empty save clears fields but keeps the secret, and the stale writer gets 409
- Evidence: revision values, the final field map and the conflict response.

### AC-009 CLI references

- Why this matters: operators work from the shell.
- **Given** a running backend and an editor token
- **When** the user runs `ans set payments/database#password`, `ans get`, `ans delete`, `ans secrets payments` and `ans fields payments/database`
- **Then** the secret is created on first write, values round-trip, lists show names only, and an invalid reference is a usage error
- Evidence: command output and exit codes.

### AC-010 Scoped bindings

- Why this matters: access is the product.
- **Given** a token bound to `payments:editor` and another bound to `payments/database:viewer`
- **When** both open the project and the second reveals a sibling secret
- **Then** the project editor sees and edits everything, the secret viewer sees only `database`, and the sibling reveal returns 403
- Evidence: `/v1/me` bindings, API matrix results and UI screens.

### AC-011 Resolve authorization

- Why this matters: a render must never mix allowed and forbidden values.
- **Given** references to one allowed and one forbidden secret
- **When** `POST /v1/resolve` runs
- **Then** the response is 403 with both references in `details.forbidden`, `values` is absent, and an all-allowed batch returns every value
- Evidence: the two responses and the absence of partial values.

### AC-012 UI projects

- Why this matters: projects are the entry point and currently cannot be created.
- **Given** an admin and a scoped user
- **When** the admin creates a project from the Projects screen and the scoped user opens the list
- **Then** the admin sees the new empty project, the scoped user sees only permitted projects, and both see loading, empty and error states
- Evidence: browser flow and the empty/list states.

### AC-013 UI secret editor

- Why this matters: the user edits a secret, not a bag of fields.
- **Given** an editor on `payments/database`
- **When** they add field rows, switch to JSON, paste a JSON object, import, export, save and press the single Reveal
- **Then** all fields render masked until Reveal, the save is atomic, invalid JSON or a non-string value is rejected next to the editor, and a removable-field warning appears before replacing
- Evidence: browser flow, network calls and the rendered masked/revealed states.

### AC-014 UI Access scopes

- Why this matters: admins manage project and secret grants in one place.
- **Given** an admin session
- **When** the admin creates an identity with a project binding and a secret binding and revokes another identity
- **Then** the list shows both scopes without token material, the one-time token panel appears once, and the revoked token fails
- Evidence: Access screen, token panel and a call with the revoked token.

### AC-015 Browser security

- Why this matters: secrets must not linger on a shared workstation.
- **Given** a secret revealed and edited in the UI
- **When** storage, the URL, history and the console are inspected
- **Then** no value appears in any of them, the project listing payload has no values, and the CSP/headers are unchanged
- Evidence: devtools inspection and a network response assertion.

### AC-016 Hard break

- Why this matters: stale manifests and stores must fail loudly, not silently.
- **Given** an old token, an old manifest and a schema-1 data directory
- **When** the caller uses `ans:payments#password`, `/v1/projects/payments/fields/password`, or starts on the old store
- **Then** the resolver returns a parse error, the route returns 404, and the backend returns `schema_unsupported` with a fresh-store instruction
- Evidence: command errors, HTTP responses and the runbook section.

### AC-017 Docs and filter

- Why this matters: Argo users copy the examples.
- **Given** the updated docs and filter suite
- **When** the examples are rendered
- **Then** every example uses `project/secret#field` or `<secret#field>`, the golden files match, and the CMP plugin needs no new configuration
- Evidence: `go test ./test/filter/...` and the docs diff.

### AC-018 Audit coverage

- Why this matters: reads and writes need attribution without leaking values.
- **Given** project create/delete, secret create/reveal/replace/delete and a field get
- **When** the operations complete
- **Then** each audit line has the caller, project, secret, field names where relevant and the decision, and none has a value
- Evidence: audit log lines for every operation.

## Assumptions

- The product is pre-release; `/v1` keeps its prefix while its semantics break, and no compatibility layer is added.
- Field values are UTF-8 strings; a JSON editor accepts an object of string values, and nested data is stored as a JSON string.
- JSON import populates the editor and replaces fields only on Save; removing fields shows a warning first.
- Project create/delete is admin-only; secret create/delete is allowed to a project editor or a secret editor of that exact name.
- Secret bindings are additive: `max(project role, secret role)`, never a downgrade; there is no deny role.
- A secret name is unique per project; a field name is unique per secret.
- The UI keeps its current React/Vite/embed stack and CSP; no new external origin.
- Operators accept a fresh store; schema-1 data is backed up, not migrated.
- The project annotation remains `anchor-safe.github.io/project`; the short token becomes `<secret#field>`.

## Success Criteria

- SC-001 A 20-reference manifest resolves in under one second against a local backend.
- SC-002 No project or secret listing response contains a field value; asserted in tests.
- SC-003 Revealing a 50-field secret in the UI completes in under 500 ms locally.
- SC-004 The browser checklist finds no value in storage, URL, history or console after the primary flows.

## Edge Cases

- Empty project with no secrets: listed for a project binding, empty state in the UI.
- Empty secret: allowed, shows zero fields, reveal returns an empty object.
- Removing the last field: the secret remains with zero fields rather than disappearing.
- Secret-only viewer: the project appears in the list with only that secret; a deep link to a sibling gives 403.
- Project editor plus secret viewer binding: the editor role wins (additive), so the UI keeps write controls.
- Duplicate project or secret name: 409 with the existing revision.
- Secret name or field name with `/`, `#`, uppercase or an empty value: 400 with a field-specific message.
- JSON with a non-string value, invalid JSON or an empty field name: the editor reports it and saves nothing.
- Schema-1 store or an old route: explicit `schema_unsupported` / 404, never a partial read.
- Raft election during a save: 503 `not_ready`, the UI offers retry and the write is not half-applied.
- Revoked token mid-session: 401 returns the UI to login and clears the in-memory secret.

## Open Questions

- none

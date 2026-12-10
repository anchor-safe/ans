# Anchor Safe Constitution

## Purpose

Anchor Safe (`ans`) is a self-hosted secret store for Kubernetes and GitOps. It organizes values as `project → environment → secret → field`, keeps them encrypted at rest, owns the only decryption boundary, replicates the store with Raft, and resolves `<ans:<project>/<env>/<secret>#<field>>` placeholders in Helm values and Kubernetes manifests at render time for Argo CD.

It exists for one job: install in minutes, create a project and environment, add a secret, reference it, sync. It is not a Vault replacement: no dynamic secrets, no PKI, no manual unseal in the default mode.

## Core Principles

### I. Single Decryption Boundary (NON-NEGOTIABLE)

- Only `ans-backend` processes hold the master key (Tink keyset).
- UI, CLI, Argo CMP/plugin, CI, and Git `MUST NOT` hold, receive, or transmit decryption keys.
- Every other component obtains plaintext exclusively through the backend API over an authenticated channel.
- The backend `MUST NOT` create plaintext Kubernetes `Secret` objects.

### II. Fail-Closed Rendering

- An unresolved, malformed, or unauthorized placeholder `MUST` fail the render with a non-empty error.
- A placeholder `MUST NOT` resolve to an empty string, to `null`, or to its own literal text.
- Placeholders `MUST NOT` be silently skipped; an unknown `|<op>` is an error.
- A short `<secret#field>` token `MUST` require both the project and environment annotations and `MUST NOT` fall back to another environment.

### III. Reference in Git, Value Never

- Git `MUST` contain only placeholders and ciphertext. Plaintext secret values `MUST NOT` appear in commits, specs, task notes, logs, or test fixtures.
- Logs, errors, metrics labels, and audit entries `MUST NOT` contain secret values; project, environment, secret, and field names and hashes are allowed.
- Test fixtures `MUST` use synthetic values explicitly marked as non-secret.

### IV. Scope Discipline

- The product is single-tenant.
- Multiple scoped identities with `viewer`/`editor` roles on a project, a `project/env`, or a `project/env/secret` are in scope; the configured root token stays the operator's break-glass admin.
- A project binding covers every environment; an environment binding covers its secrets; the strongest grant wins.
- `default_viewer` and `admin` remain global and opt-in.
- Environments are immutable after creation; renaming, env-scoped admin roles, and per-env keys or backups are out of scope until an explicit constitution amendment.
- Replication is in scope and is delivered by Raft; it is not an optional add-on.
- Multi-tenancy across installations, product/workspace grouping, per-field authorization, KMS, CRD storage, value versioning, pinning, and dynamic secrets are out of scope until an explicit constitution amendment.
- A new external component or dependency requires an amendment, not a drive-by addition.
- Prefer the smallest mechanism that satisfies the active work item.

### V. Simplicity and Operability

- Installation `MUST` be a single Helm install that produces: one StatefulSet (3 replicas), 3 PVCs, one headless Service, one auto-generated key volume, and the Argo repo-server sidecar.
- The key `MUST` be generated automatically on first start; the default mode `MUST NOT` require a manual unseal step.
- Cluster bootstrap `MUST` be explicit and idempotent, and `MUST NOT` be triggered from more than one node.
- A restarted node `MUST` rejoin the cluster automatically with no human action.
- Loss of one node `MUST NOT` interrupt reads or writes; the system `MUST` keep serving with 2 of 3 nodes.
- One keyset and one backup cover the whole store; environments `MUST NOT` introduce separate keys, backup destinations, or restore paths.
- Backup and restore `MUST` be documented as copy-paste commands, and the restore path `MUST` be exercised in a test before the feature is archived.

### VI. Traceability and Proof (NON-NEGOTIABLE)

- Every completed task carries a `Proof:` line pointing to an existing artifact.
- Public behavior changes (HTTP API, placeholder grammar, storage format, UI contract) `MUST` be reflected in the active work item before merge.
- Behavior or contract changes `MUST` update the matching docs and module-context/changelog in the same change.

## Non-Negotiable Rules

- Rules in this section are `MUST` / `MUST NOT` and are enforceable.
- Implementation `MUST` follow the active work item (`do.md` card or package `spec.md`/`tasks.md`) and remain in declared scope.
- Work `MUST NOT` proceed from ambiguous or placeholder requirements.
- Public behavior changes `MUST` be reflected in the active work item before merge.
- If implementation conflicts with this constitution, amend the constitution first.
- Secret plaintext `MUST NOT` be persisted by any component; it exists only in the memory of `ans-backend` for the duration of a request and in the caller's memory for the duration of a render.
- The placeholder grammar `<ans:<project>/<env>/<secret>#<field>[|<op>...]>` is a public contract; the bare `ans:` form is an inline alias, the short form needs project and environment annotations, and changing any of these requires a spec and a constitution amendment.
- Storage `MUST` use schema 4: an encrypted project index carrying environment metadata plus one encrypted record per secret; the environment is part of the secret document and its AAD. Schemas 1–3 `MUST` be rejected with an actionable error and no compatibility layer.
- Every secret `MUST` live in an environment; an environment name `MUST` be unique per project; a secret name `MUST` be unique per environment; an environment `MUST` be deleted only while empty.
- Identities `MUST` support `project`, `project/env`, and `project/env/secret` bindings; the stronger role wins, and a secret binding `MUST NOT` downgrade a project or environment editor.
- Every backend endpoint except `/healthz` and `/readyz` `MUST` authenticate the caller and authorize the operation; authorization is deny by default.
- Token secrets `MUST` be stored only as hashes; no endpoint may return a token after creation.
- `ans-backend` `MUST` run as non-root with a read-only root filesystem and satisfy PSA `restricted`.
- All writes `MUST` be applied through the Raft leader; a follower `MUST` forward the request or reject it, and `MUST NOT` write to its local store.
- Raft log entries and snapshots `MUST` contain ciphertext only. Plaintext and key material `MUST NOT` be replicated through Raft.
- Encryption `MUST` happen before `raft.Apply` so the replicated FSM is deterministic.
- A production cluster `MUST` run exactly 3 voting nodes; a 1-node cluster is allowed only for local development and tests.
- Reads `MUST` be served by the leader and `MUST` be guarded against a deposed leader returning stale values.
- Generated or local artifacts `ui/dist/`, `bin/`, `dist/`, `data/`, and `devkeys/` `MUST NOT` be edited by hand.

## Constraints

- Go single static binary, `CGO_ENABLED=0`, distroless image.
- Storage: `go.etcd.io/bbolt` as the replicated state machine, `github.com/hashicorp/raft` for consensus, `github.com/hashicorp/raft-boltdb/v2` for the Raft log and stable store, one process per node.
- Raft transport `MUST` use TLS between peers; peer discovery `MUST` use the headless Service DNS names.
- The cluster identifier and store identifier `MUST` be replicated state, generated once at bootstrap, and included in the encryption `AAD`.
- Cryptography: Tink (`github.com/tink-crypto/tink-go/v2`) keyset with AES-256-GCM. Hand-rolled primitives and custom envelope wire formats are forbidden.
- Authenticated data (`AAD`) `MUST` bind the store identifier, project name, environment name for a secret record, record kind, secret ID for a secret record, and revision; secret and field names stay inside the ciphertext of the index or secret document.
- Key material at rest: a Tink keyset file on a dedicated volume (PVC) mounted into the backend, mode `0600`, read at startup. Key material `MUST NOT` be supplied through environment variables and `MUST NOT` be written to the Raft log.
- HTTP routes `MUST` be registered through `go-chi/chi`; the process `MUST NOT` use `http.DefaultServeMux` for application routes.
- Configuration `MUST` be resolved by `spf13/viper` with the precedence: flags > environment > config file > defaults. A configuration key `MUST NOT` be read directly from `os.Getenv` in feature code.
- CLI commands `MUST` be built with `spf13/cobra`.
- Value-bearing responses `MUST` send `Cache-Control: no-store`.
- Supported placeholder operations are exactly: `b64`, `url`, `json`, `int`, `float`, `bool`, `sha256sum`, `jsonParse`, `jsonPath(...)`, `yamlPath(...)`, and `split(sep).N`.
- Identity tokens `MUST` be opaque random secrets; only a SHA-256 hash is persisted. The root credential comes from configuration and is never persisted.
- The UI `MUST` be a React/Vite SPA embedded in `ans-backend`; no external CDN, font, or runtime origin.
- No CRDs in MVP.

## Tech Stack

- Language: Go (stable, pinned in `go.mod`)
- Consensus: `github.com/hashicorp/raft`, `github.com/hashicorp/raft-boltdb/v2`
- Storage: `go.etcd.io/bbolt` (FSM state)
- Cryptography: `github.com/tink-crypto/tink-go/v2`
- HTTP routing: `github.com/go-chi/chi/v5` on top of `net/http`
- Configuration: `github.com/spf13/viper`
- YAML: `gopkg.in/yaml.v3`
- CLI: `github.com/spf13/cobra`
- UI: React + Vite + Tailwind CSS, embedded into `ans-backend`
- Packaging: Helm chart; `docker-compose` for local development (1-node Raft)
- Tests: Go `go test -race`, Vitest, Helm render checks, `kind` for end-to-end with Argo CD

## Core Architecture

Components:

- `ans-backend` — StatefulSet with 3 replicas. Each pod runs the HTTP API, a Raft node, a bbolt FSM, the S3 backup/key-escrow schedulers, and the embedded UI.
- `ans` CLI — thin API client; also ships the `ans resolve` render filter and `ans generate` CMP entrypoint.
- Helm chart — StatefulSet, headless Service, 3 PVCs, key volume, optional `argocd-repo-server` sidecar patch and scoped plugin-token bootstrap.
- Argo CMP — runs `helm template`, `kustomize build`, or plain YAML, then resolves references.

Hierarchy and write path:

1. A project contains environments; an environment contains secrets; a secret contains fields.
2. Caller (UI/CLI) submits a value for `project/env/secret/field` to any pod.
3. A follower forwards the request to the leader; it never writes locally.
4. Leader decrypts the project index and the affected secret, applies the change, encrypts the index and secret envelopes with typed AAD including the environment, and submits them as one transaction.
5. Leader calls `raft.Apply` with the ciphertext envelope; the FSM writes the blob to bbolt on every node.
6. The request returns success only after quorum acknowledgement.

Read path: a follower forwards to the leader; the leader serves from its FSM after confirming it still holds leadership.

Resolve path: the CMP batches all placeholders from one render into a single `POST /v1/resolve`; the leader decrypts and returns values plus the revision.

Storage layout (bbolt FSM): `projects` (project -> encrypted index carrying environments and secret metadata), `secrets` (`project/<opaque-id>` -> encrypted secret record carrying the environment in its document and AAD), `identities`, `meta` (cluster ID, store ID, format version). Raft log and stable store live in `raft-boltdb` files; snapshots use the Raft file snapshot store. Every node stores ciphertext only.

API surface:

- `GET /healthz`, `GET /readyz`, `GET /metrics`, `GET /v1/cluster`, `GET /v1/me`
- `GET /v1/projects`, `POST /v1/projects`
- `GET /v1/projects/{project}`, `DELETE /v1/projects/{project}`
- `POST /v1/projects/{project}/envs`, `DELETE /v1/projects/{project}/envs/{env}`
- `POST /v1/projects/{project}/envs/{env}/secrets`
- `GET|PUT|DELETE /v1/projects/{project}/envs/{env}/secrets/{secret}`
- `PUT|GET|DELETE /v1/projects/{project}/envs/{env}/secrets/{secret}/fields/{field}`
- `POST /v1/resolve`, `POST /v1/applications/refs`
- `/v1/identities` create/list/update/rotate/delete
- `/v1/audit`, `/v1/backups/*`, `/v1/key-escrow/*`, `/v1/cluster/voters*`

Placeholder pipeline: substitution is post-render and YAML-aware; a string that is valid base64 and decodes to text containing a placeholder is substituted and re-encoded, so `{{ .Values.x | b64enc }}` works.

## Product Scope (MVP)

In scope:

- Install via one Helm command; auto-generated key; no unseal.
- 3-node Raft cluster with automatic leader election, write forwarding, and failover; tolerates one node loss.
- First-class environments with description and creation time; independent secrets per environment; empty-environment deletion only.
- Create, read, update, and delete projects, environments, secrets, and fields through CLI and the embedded UI.
- UI project overview with environment cards, separate environment workspace, project → environment sidebar tree, and secret detail/reveal.
- Scoped identities with `viewer`/`editor` roles on a project, `project/env`, or `project/env/secret`; root admin; identity management through API, CLI, and UI.
- Resolve `<ans:<project>/<env>/<secret>#<field>>` in Helm values and plain manifests through the Argo CMP, with project+environment annotations for the short form.
- Operations: `b64`, `url`, `json`, `int`, `float`, `bool`, `sha256sum`, `jsonParse`, `jsonPath`, `yamlPath`, `split`.
- Audit events (caller, project, environment, secret, field, decision) as JSON on stdout, never containing values.
- S3 backup/restore of the schema-4 store and separate key-escrow support.
- Argo CD refresh on changed fields, scoped plugin tokens, and environment-scoped plugin bindings.

Out of scope: multi-tenancy across installations, product/workspace grouping, per-env keysets or backup destinations, env rename, env-scoped admin roles, default environments, two-segment reference compatibility, per-field authorization, KMS, CRD storage, value versioning and `@N` pinning, opaque field identifiers, reveal approval workflow, dynamic secrets, PKI, CSI projection, runtime secretless access.

## Threat Model (MVP)

Protected against:

- Ciphertext leaked through Git, backups of the store file, or read access to the data volumes alone.
- Any reader of the PVCs without access to the key `Secret`.
- Accidental plaintext in logs and Git history.
- Loss of one node: quorum of 2 keeps reads and writes available.
- Cross-environment value mixing through a mismatched index, secret document, or AAD.

Not protected against:

- An attacker holding both the data volumes and the key `Secret`.
- A compromised `ans-backend` pod or its service account; every replica holds the key and can decrypt.
- A caller holding the root credential can read every project.
- A caller holding a scoped token can read and reveal only the project, environment, or secret scopes bound to it.
- Loss of two nodes: quorum is lost and the cluster fails closed.

## Language Policy

- Documentation language: English
- Agent interaction language: English
- Code comment language: English

## Development Workflow

- Each work item MUST be developed in a dedicated git branch.
- Feature branches SHOULD follow the project's feature branch naming convention such as `feature/<slug>`.
- An ordinary bounded task SHOULD start with `/spk-do` and a `do.md` card.
- Package work (`spec.md` + `tasks.md`) is an escalation for multi-module, contract/data/security, cross-service, or unclear work.
- Plans and tasks SHOULD be derived from the active card or spec and remain aligned with it.
- Implementation, cards, specs, plans, and tasks MUST comply with this constitution.
- If work reveals a conflict with this constitution, the constitution MUST be amended before incompatible implementation proceeds.
- Behavior or contract changes MUST update the matching docs and module-context/changelog in the same change.

## Definition of Done

- A task is done only with observable proof: changed files, targeted test output, or command result.
- Evidence for completed tasks is recorded in `do.md` or `tasks.md` as a `Proof:` line directly under the checked task:
  - format: `Proof: <kind> <path> [<anchor>]`, where `kind` is `code|test|docs|chore|command|manual`, `path` is a repo-root-relative path, and `anchor` is the owning function/test/type name (optional but recommended).
  - examples:
    - `Proof: code cmd/ans-backend/main.go main`
    - `Proof: test internal/resolve/resolve_test.go TestBase64Aware`
    - `Proof: docs docs/install.md`
    - `Proof: command exit=0 go test -race ./...`
- Every completed task (`[x]`) MUST have at least one `Proof:` entry; a checked task without one is not done and will be blocked by `speckeep check` and `speckeep archive`.
- Proof entries MUST point to existing files; anchors SHOULD resolve to the owning symbol. Missing files are hardened errors; missing anchors are warnings.
- The pre-done checks MUST pass: `make verify`, `make ui-check`, `make helm-lint`, and `bash test/helm/plugin-token-bootstrap.sh`.
- Verification MUST confirm acceptance-criteria coverage before archive.

## Repository Map Policy

- `REPOSITORY_MAP.md` is a compact code-navigation index, not a process document.
- Update the map only when code structure/navigation changes materially.
- Map updates MUST be minimal-diff and in-place; do not rewrite unchanged sections.
- Exclude operational/spec artifacts from indexing when configured by project policy.

## Governance

- This constitution is authoritative for project decisions.
- Changes to architecture, specs, plans, and tasks MUST comply with these principles.
- If implementation conflicts with this constitution, the constitution wins unless it is explicitly amended first.
- Amend by patching this file, preserving mandatory sections and keeping guidance concrete and testable.

## Constitution Metadata

- Version: 2.0.0
- Product version: 0.7.0
- Ratified: 2026-11-26
- Last Amended: 2026-12-10

## Last Updated

2026-12-10

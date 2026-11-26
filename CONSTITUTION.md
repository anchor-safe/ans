# Anchor Safe Constitution

## Purpose

Anchor Safe (`ans`) is a minimal, self-hosted secret store for Kubernetes and GitOps. It keeps secret values encrypted at rest, owns the only decryption boundary, replicates its store with Raft for fault tolerance, and resolves `<ans:<project>/<secret>#<field>>` placeholders in Helm values and Kubernetes manifests at render time for Argo CD.

It exists for one job: install in minutes, create a secret, reference it, sync. It is not a Vault replacement: no dynamic secrets, no PKI, no manual unseal in the default mode.

## Core Principles

### I. Single Decryption Boundary (NON-NEGOTIABLE)

- Only `ans-backend` processes hold the master key (Tink keyset) and, later, KMS credentials.
- UI, CLI, Argo CMP/plugin, CI, and Git `MUST NOT` hold, receive, or transmit decryption keys.
- Every other component obtains plaintext exclusively through the backend API over an authenticated channel.
- The backend `MUST NOT` create plaintext Kubernetes `Secret` objects.

### II. Fail-Closed Rendering

- An unresolved, malformed, or unauthorized placeholder `MUST` fail the render with a non-empty error.
- A placeholder `MUST NOT` resolve to an empty string, to `null`, or to its own literal text.
- Placeholders `MUST NOT` be silently skipped; an unknown `|<op>` is an error.

### III. Reference in Git, Value Never

- Git `MUST` contain only placeholders and ciphertext. Plaintext secret values `MUST NOT` appear in commits, specs, task notes, logs, or test fixtures.
- Logs, errors, metrics labels, and audit entries `MUST NOT` contain secret values; project, secret, and field names and hashes are allowed.
- Test fixtures `MUST` use synthetic values explicitly marked as non-secret.

### IV. Minimum Viable Surface (Scope Discipline)

- MVP is single-tenant.
- Multiple scoped identities with `viewer`/`editor` roles on a project or on a `project/secret` are in scope; the configured root token stays the operator's break-glass admin.
- Replication is in scope and is delivered by Raft; it is not an optional add-on.
- Multi-tenancy across installations, per-field authorization (access stops at the secret), KMS, CRD storage, value versioning, pinning, and dynamic secrets are out of scope until an explicit constitution amendment.
- A new external component or dependency requires an amendment, not a drive-by addition.
- Prefer the smallest mechanism that satisfies the active spec.

### V. Simplicity and Operability

- Installation `MUST` be a single Helm install that produces: one StatefulSet (3 replicas), 3 PVCs, one headless Service, one auto-generated key volume, and the Argo repo-server sidecar.
- The key `MUST` be generated automatically on first start; the default mode `MUST NOT` require a manual unseal step.
- Cluster bootstrap `MUST` be explicit and idempotent, and `MUST NOT` be triggered from more than one node.
- A restarted node `MUST` rejoin the cluster automatically with no human action.
- Loss of one node `MUST NOT` interrupt reads or writes; the system `MUST` keep serving with 2 of 3 nodes.
- Backup and restore `MUST` be documented as copy-paste commands, and the restore path `MUST` be exercised in a test before the feature is archived.

### VI. Traceability and Proof (NON-NEGOTIABLE)

- Every completed task carries a `Proof:` line pointing to an existing artifact.
- Public behavior changes (HTTP API, placeholder grammar, storage format) `MUST` be reflected in the active spec before merge.

## Non-Negotiable Rules

- Rules in this section are `MUST` / `MUST NOT` and are enforceable.
- Implementation `MUST` follow active spec/plan/tasks and remain in declared scope.
- Work `MUST NOT` proceed from ambiguous or placeholder requirements.
- Public behavior changes `MUST` be reflected in specs/tasks before merge.
- If implementation conflicts with this constitution, amend constitution first.
- Secret plaintext `MUST NOT` be persisted by any component; it exists only in the memory of `ans-backend` for the duration of a request and in the caller's memory for the duration of a render.
- The placeholder grammar `<ans:<project>/<secret>#<field>[|<op>...]>` is a public contract; the bare `ans:` form is an inline alias, and changing either requires a spec and a constitution amendment.
- Storage `MUST` use schema 3: an encrypted project index plus one encrypted record per secret; schema-1 and schema-2 records `MUST` be rejected with an actionable error and no compatibility layer.
- Every backend endpoint except `/healthz` and `/readyz` `MUST` authenticate the caller and authorize the operation; authorization is deny by default.
- Token secrets `MUST` be stored only as hashes; no endpoint may return a token after creation.
- `ans-backend` `MUST` run as non-root with a read-only root filesystem and satisfy PSA `restricted`.
- All writes `MUST` be applied through the Raft leader; a follower `MUST` forward the request or reject it, and `MUST NOT` write to its local store.
- Raft log entries and snapshots `MUST` contain ciphertext only. Plaintext and key material `MUST NOT` be replicated through Raft.
- Encryption `MUST` happen before `raft.Apply` so the replicated FSM is deterministic.
- A production cluster `MUST` run exactly 3 voting nodes; a 1-node cluster is allowed only for local development and tests.
- Reads `MUST` be served by the leader and `MUST` be guarded against a deposed leader returning stale values.

## Constraints

- Go single static binary, `CGO_ENABLED=0`, distroless image.
- Storage: `go.etcd.io/bbolt` as the replicated state machine, `github.com/hashicorp/raft` for consensus, `github.com/hashicorp/raft-boltdb/v2` for the Raft log and stable store, one process per node.
- Raft transport `MUST` use TLS between peers; peer discovery `MUST` use the headless Service DNS names.
- The cluster identifier and store identifier `MUST` be replicated state, generated once at bootstrap, and included in the encryption `AAD`.
- Cryptography: Tink (`github.com/tink-crypto/tink-go/v2`) keyset with AES-256-GCM. Hand-rolled primitives and custom envelope wire formats are forbidden.
- Authenticated data (`AAD`) `MUST` bind the store identifier, project name, record kind, secret ID for a secret record, and revision; secret and field names stay inside the ciphertext of the index or secret document.
- Key material at rest: a Tink keyset file on a dedicated volume (PVC) mounted into the backend, mode `0600`, read at startup. A Kubernetes `Secret` may replace the volume later. Key material `MUST NOT` be supplied through environment variables and `MUST NOT` be written to the Raft log.
- HTTP routes `MUST` be registered through `go-chi/chi`; the process `MUST NOT` use `http.DefaultServeMux` for application routes.
- Configuration `MUST` be resolved by `spf13/viper` with the precedence: flags > environment > config file > defaults. A configuration key `MUST NOT` be read directly from `os.Getenv` in feature code.
- CLI commands `MUST` be built with `spf13/cobra`.
- Value-bearing responses `MUST` send `Cache-Control: no-store`.
- Supported placeholder operations are exactly: `b64`, `url`, `json`, `int`, `float`, `bool`, `sha256sum`, `jsonParse`, `jsonPath(...)`, `yamlPath(...)`, and `split(sep).N`.
- Identity tokens `MUST` be opaque random secrets; only a SHA-256 hash is persisted. The root credential comes from configuration and is never persisted.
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
- UI: minimal static assets embedded into `ans-backend`
- Packaging: Helm chart; `docker-compose` for local development (1-node Raft)
- Tests: `go test -race`, table-driven tests, `kind` for end-to-end with a 3-node cluster

## Core Architecture

Components:

- `ans-backend` - StatefulSet with 3 replicas. Each pod runs the HTTP API, a Raft node, and a bbolt FSM.
- `ans` CLI - thin API client; also ships the `ans resolve` render filter used by the Argo CMP.
- Helm chart - StatefulSet, headless Service, 3 PVCs, key volume, optional `argocd-repo-server` sidecar patch.
- Argo CMP - runs `helm template` (or `kustomize build`), then `ans resolve`.

Write path:

1. Caller (UI/CLI) submits a secret field value to any pod.
2. A follower forwards the request to the leader; it never writes locally.
3. Leader decrypts the project index and the affected secret, applies the change, encrypts the index and secret envelopes with typed AAD, and submits them as one transaction.
4. Leader calls `raft.Apply` with the ciphertext envelope; the FSM writes the blob to bbolt on every node.
5. The request returns success only after quorum acknowledgement.

Read path: a follower forwards to the leader; the leader serves from its FSM after confirming it still holds leadership.

Resolve path: the CMP batches all placeholders from one render into a single `POST /v1/resolve`; the leader decrypts and returns values plus the revision.

Storage layout (bbolt FSM): `projects` (project -> encrypted index), `secrets` (`project/<opaque-id>` -> encrypted secret record), `identities`, `meta` (cluster ID, format version). Raft log and stable store live in `raft-boltdb` files; snapshots use the Raft file snapshot store. Every node stores ciphertext only.

API surface (MVP):

- `GET /healthz`, `GET /readyz`
- `GET /v1/projects`, `POST /v1/projects`
- `GET /v1/projects/{name}`, `DELETE /v1/projects/{name}`
- `POST /v1/projects/{name}/secrets`
- `GET /v1/projects/{name}/secrets/{secret}`
- `PUT /v1/projects/{name}/secrets/{secret}`, `DELETE /v1/projects/{name}/secrets/{secret}`
- `PUT|GET|DELETE /v1/projects/{name}/secrets/{secret}/fields/{field}`
- `GET /v1/me`, `/v1/identities`
- `POST /v1/resolve`

Placeholder pipeline: substitution is post-render and YAML-aware; a string that is valid base64 and decodes to text containing a placeholder is substituted and re-encoded, so `{{ .Values.x | b64enc }}` works.

## Product Scope (MVP)

In scope:

- Install via one Helm command; auto-generated key; no unseal.
- 3-node Raft cluster with automatic leader election, write forwarding, and failover; tolerates one node loss.
- Create, read, update, and delete secrets and their fields through CLI and the embedded UI.
- Scoped identities with `viewer`/`editor` roles on a project or a `project/secret`, a root admin, and identity management through the API and CLI.
- Resolve placeholders in Helm values and plain manifests through the Argo CMP.
- Operations: `b64`, `url`, `json`, `int`, `float`, `bool`.
- Audit events (caller, project, secret, field, decision) as JSON on stdout, never containing values.
- Backup and restore of the Raft snapshot, PVCs, and key volume.

Out of scope: multi-tenancy across installations, per-field authorization, KMS, CRD storage, value versioning and `@N` pinning, opaque field identifiers, reveal approval workflow, dynamic secrets, PKI, CSI projection, runtime secretless access.

## Threat Model (MVP)

Protected against:

- Ciphertext leaked through Git, backups of the store file, or read access to the data volumes alone.
- Any reader of the PVCs without access to the key `Secret`.
- Accidental plaintext in logs and Git history.
- Loss of one node: quorum of 2 keeps reads and writes available.

Not protected against:

- An attacker holding both the data volumes and the key `Secret`.
- A compromised `ans-backend` pod or its service account; every replica holds the key and can decrypt.
- A caller holding the root credential can read every project.
- A caller holding a scoped token can read and reveal only the projects or secrets bound to it.
- Loss of two nodes: quorum is lost and the cluster fails closed.

## Language Policy

- Documentation language: English
- Agent interaction language: English
- Code comment language: English

## Development Workflow

- Each feature MUST be developed in a dedicated git branch.
- Feature branches SHOULD follow the project's feature branch naming convention such as `feature/<slug>`; only `/spk-spec` and `/spk-propose` create or switch branches.
- Work SHOULD begin from an explicit spec before implementation starts.
- Plans and tasks SHOULD be derived from the active spec and remain aligned with it.
- Implementation, specs, plans, and tasks MUST comply with this constitution.
- If work reveals a conflict with this constitution, the constitution MUST be amended before incompatible implementation proceeds.

## Definition of Done

- A task is done only with observable proof: changed files, targeted test output, or command result.
- Evidence for completed tasks is recorded in `tasks.md` as a `Proof:` line directly under the checked task:
  - format: `Proof: <kind> <path> [<anchor>]`, where `kind` is `code|test|docs|chore`, `path` is a repo-root-relative path, and `anchor` is the owning function/test/type name (optional but recommended).
  - examples:
    - `Proof: code cmd/ans-backend/main.go main`
    - `Proof: test internal/resolve/resolve_test.go TestBase64Aware`
    - `Proof: docs docs/install.md`
- Every completed task (`[x]`) MUST have at least one `Proof:` entry; a checked task without one is not done and will be blocked by `speckeep check` and `speckeep archive`.
- Proof entries MUST point to existing files; anchors SHOULD resolve to the owning symbol.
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

- Version: 1.5.0
- Ratified: 2026-11-26
- Last Amended: 2026-11-26

## Last Updated

2026-11-26

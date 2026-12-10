# Anchorage integration — Helm and ans key source

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/anchorage/module-context/context.md, cmd/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: make Anchorage installable from the Helm chart, with the envelope in a Kubernetes Secret, ans-backend fetching the keyset from Anchorage, one-step bootstrap and rotation tooling.
- Out of scope: cloud KMS/TPM unseal, TokenReview identity, automatic rotation, changing the value API or the ans data format.

## Goal

`helm install` with `anchorage.enabled=true` deploys Anchorage and the backend without a keyset Secret, a copy-key init container or the drop-anchor job. The operator runs one `cast-off --init` command and the cluster serves; a restart takes a tow when a replica is alive.

## Requirements

- RQ-001 Add a Kubernetes Secret store for the `ans-anchorage-1` envelope: read, create, update with `resourceVersion`, no PVC.
- RQ-002 Add `--key-source=anchorage` to ans-backend: fetch `GET /v1/anchorage/keyset`, retry while `moored`, write the keyset to a 0600 `--key-file`, fail on bad token or invalid keyset.
- RQ-003 Add `cast-off --init` (API `init:true`) that creates the keyset when the store is empty and then goes `underway`.
- RQ-004 Add `ans anchorage keyset --out` and `ans anchorage replace --in` so an operator can run the existing offline rotation and push the new keyset back.
- RQ-005 Add Helm `anchorage` resources: Deployment (2 replicas), Service, token Secret, RBAC for the envelope Secret, PDB, anti-affinity and NetworkPolicy.
- RQ-006 When `anchorage.enabled=true`, the backend StatefulSet must skip `copy-key`, skip the drop-anchor job, use a memory-backed `/keys` volume and pass `--key-source=anchorage`, `--anchorage-url` and `--anchorage-token-file`.
- RQ-007 Include the `ans` client in the backend image so bootstrap and rotation work from one `kubectl exec`.
- RQ-008 Keep the default `anchorage.enabled=false` so the current key-Secret install is unchanged.
- RQ-009 Cover the Secret store, key fetch, bootstrap and rotation paths with tests; render and lint both chart modes.
- RQ-010 Document the one manual bootstrap, the no-auto-unseal boundary and the rotation procedure.
- RQ-011 Add a reproducible kind end-to-end script and CI job covering install, cast off, peer tow, value read, rotation, replica restart and backend restart.
- RQ-012 Provide a k3s/Kubernetes quickstart using Helm: install, cast off, UI, CLI, scoped role, audit, Crow's Nest, rotation and cleanup.

## Non-Goals

- Auto-unseal from a Secret or KMS; full cold start stays manual.
- Per-workload TokenReview identity and mTLS between ans and Anchorage in this package.
- Automatic rotation or re-encryption orchestration.
- A new value API or any change to the store schema.

## Acceptance Criteria

### AC-001 Kubernetes Secret store

- Why: no PVC or plaintext key in the pod.
- **Given** an in-cluster Secret and an Anchorage replica, **When** the envelope is saved twice, **Then** it is created then updated with `resourceVersion`, and `Load` returns the same bytes.
- Evidence: `internal/anchorage/kube_test.go`.

### AC-002 Key source

- Why: the backend must not need a keyset Secret.
- **Given** an Anchorage service that is `moored`, **When** ans-backend starts with `--key-source=anchorage`, **Then** it retries; **When** the service is cast off, **Then** the backend writes a 0600 key file, loads it and reports the same primary key.
- Evidence: `cmd/ans-backend/keysource_test.go`.

### AC-003 One-step bootstrap

- Why: a fresh install must not require a separate init job.
- **Given** an empty Secret store, **When** an operator runs `cast-off --init`, **Then** the keyset is created, the envelope is persisted and the service is `underway`.
- Evidence: `internal/anchorage/service_test.go`, `cmd/ans/anchorage_test.go`.

### AC-004 Helm modes

- Why: installation must work from the chart.
- **Given** `anchorage.enabled=true`, **When** the chart is rendered, **Then** Anchorage Deployment/Service/Token/RBAC/PDB/NetworkPolicy exist, the backend has no key Secret or copy-key init container, and `--key-source=anchorage` is set; with `false`, the current install renders unchanged.
- **Given** `restore.enabled=true` with Anchorage, **Then** a `fetch-key` init container downloads the keyset before `restore-data`.
- Evidence: `helm template` output, `make helm-lint`, `test/helm/anchorage-render.sh`.

### AC-005 Rotation path

- Why: key rotation must remain possible without a key file in the cluster.
- **Given** an `underway` Anchorage, **When** the operator exports the keyset, rotates it offline and replaces it, **Then** the version increments and a restarted backend loads the new primary key.
- Evidence: `cmd/ans/anchorage_test.go`, `docs/anchorage.md`.

### AC-006 Kind end-to-end

- Why: the chart and key source must work on a real cluster, not only in mocks.
- **Given** a disposable kind cluster, **When** `test/e2e-kind/anchorage/run.sh` runs, **Then** the chart installs with Anchorage enabled, one replica casts off, the second tows, the backend fetches the keyset, a value round trip passes, rotation changes the backend primary key, and replica/backend restarts recover.
- Evidence: `test/e2e-kind/anchorage/run.sh`, `kind-e2e.log`, `.github/workflows/kind-e2e.yml`.

### AC-007 Kubernetes quickstart

- Why: a new operator needs one path from install to a real secret.
- **Given** a k3s/Kubernetes cluster, **When** the operator follows `docs/quickstart.md`, **Then** the chart installs with Anchorage, one cast off starts the backend, the UI and CLI create and read a value, a viewer token gets 403, audit/Crow's Nest are visible and cleanup is documented.
- Evidence: `docs/quickstart.md`, `README.md` link, kind e2e for the same commands.

## Assumptions

- The operator can run one `kubectl exec` after install; unattended unseal is explicitly not a goal.
- The backend image can carry both `ans-backend` and `ans` without a size concern.
- In-cluster HTTP between ans and Anchorage is acceptable behind NetworkPolicy; mTLS stays a later hardening step.
- Release stays at 0.7.0.

## Open Questions

none — Helm is opt-in, bootstrap is manual by design.

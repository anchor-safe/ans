# Ops Hardening Tasks

## Phase Contract

Inputs: `spec.md`, constitution, module contexts for `cmd`, `internal/backup`, `internal/store/raft`, `deploy/helm`.
Outputs: graceful worker shutdown, Raft logs, Prometheus metrics, chart PDB/NetworkPolicy/SA hygiene, release provenance/SBOM/multi-arch,, tests and docs.
Stop if: a change needs a new persisted format or a chart-managed TLS implementation.

## Surface Map

| Surface | Tasks |
|---------|-------|
| `internal/backup/service.go`, `internal/keyescrow/service.go`, `cmd/ans-backend/main.go` | T1.1, T1.2 |
| `internal/store/raft/node.go` | T2.1 |
| `internal/metrics/`, `internal/api/router.go`, `internal/api/middleware.go` | T2.2, T2.3 |
| `deploy/helm/templates/`, `deploy/helm/values.yaml` | T3.1, T3.2 |
| `.github/workflows/release.yml`, `.github/workflows/ci.yml` | T4.1, T4.2 |
| docs, module contexts, changelogs | T5.2 |

## Implementation Context

- MVP Goal: make the process observable and safely stoppable, and make releases/deployments production-shaped.
- Acceptance Boundaries: AC-001 — AC-006.
- Key Rules:
  - No secret values, tokens or identities in `/metrics` or Raft logs.
  - Shutdown is bounded and waits for in-flight workers; no detached goroutine.
  - `latest` moves only for stable semver tags.
- Data/Domain Invariants:
  - Metrics are additive; no existing endpoint changes.
  - PDB/NetworkPolicy are opt-in and render no resources when disabled.
  - Release artifacts keep the same names/tags for stable versions.
- Contracts/Protocols:
  - `/metrics` is Prometheus text and unauthenticated.
  - `ans_ready` is 0/1; `ans_http_requests_total{method,status}`; `ans_http_request_duration_seconds{method}`; `ans_audit_dropped_total`.
  - `pdb.enabled`, `networkPolicy.enabled`, `networkPolicy.ingressNamespaceSelector`.
- Proof Signals: lifecycle tests, metrics exposition test, Helm render assertions, workflow review, full gates.
- Out of Scope: snapshot streaming, tracing/OTel, automated kind e2e.

## Phase 1: Worker Lifecycle

Goal: a shutdown never abandons a backup or escrow upload and never leaves a detached goroutine.

- [x] T1.1 Add `Wait`/`Close` with a timeout and a `sync.WaitGroup` to `backup.Service` and `keyescrow.Service`; make `Start` track the goroutine and cancel on close. Touches: internal/backup/service.go, internal/keyescrow/service.go, internal/backup/service_test.go, internal/keyescrow/service_test.go
      Proof: test internal/backup/service_test.go TestServiceCloseCancelsRun
- [x] T1.2 Wire bounded shutdown in `main`: wait for `scheduler.Stop()`, call key-escrow `Close`, and keep the HTTP drain first. Touches: cmd/ans-backend/main.go, cmd/module-context/context.md
      Proof: code cmd/ans-backend/main.go

## Phase 2: Raft Logs and Metrics

Goal: the process reports health and request behavior without leaking values.

- [x] T2.1 Add a redacting `slog` writer to `raftstore.Options` and replace `LogOutput = io.Discard`; never log command payloads. Touches: internal/store/raft/node.go, internal/store/raft/node_test.go, internal/store/raft/membership.go
      Proof: test internal/store/raft/log_test.go TestRaftLogWriterRoutesLevels
- [x] T2.2 Add a small `internal/metrics` registry with HTTP counters/histogram, readiness/up and audit-drop counters, and a `/metrics` handler. Touches: internal/metrics/metrics.go, internal/metrics/metrics_test.go, internal/api/router.go, internal/api/middleware.go, internal/api/handlers.go
      Proof: test internal/metrics/metrics_test.go TestMetricsExposition
- [x] T2.3 Instrument the API middleware and audit-drop path; wire the registry from `main` and add an exposition test. Touches: cmd/ans-backend/main.go, internal/api/router.go, internal/api/middleware.go, internal/api/api_test.go, internal/api/audit_emit_test.go
      Proof: test internal/api/metrics_test.go TestMetricsEndpoint

## Phase 3: Deploy Hardening

Goal: the chart can express disruption and network boundaries without pretending to own TLS.

- [x] T3.1 Add optional PDB and NetworkPolicy templates and values; document the ingress namespace selector and default-off behavior. Touches: deploy/helm/templates/pdb.yaml, deploy/helm/templates/networkpolicy.yaml, deploy/helm/values.yaml, deploy/helm/templates/NOTES.txt
      Proof: code deploy/helm/templates/pdb.yaml
- [x] T3.2 Set `automountServiceAccountToken: false` on the backend pod and document TLS termination/service exposure. Touches: deploy/helm/templates/backend-statefulset.yaml, deploy/helm/values.yaml, docs/runbook.md, deploy/helm/module-context/context.md
      Proof: code deploy/helm/templates/backend-statefulset.yaml

## Phase 4: Release and CI

Goal: stable-only `latest`, multi-arch signed provenance, and rendered-manifest validation.

- [x] T4.1 Update release workflow: multi-arch images, provenance/SBOM, stable-only latest tagging, and keep Helm push/checksums. Touches: .github/workflows/release.yml
      Proof: code .github/workflows/release.yml
- [x] T4.2 Add kubeconform validation of rendered manifests to CI while keeping go/helm/image jobs. Touches: .github/workflows/ci.yml
      Proof: code .github/workflows/ci.yml

## Phase 5: Validation and Closeout

Goal: leave a gated, documented package.

- [x] T5.1 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `staticcheck ./...`, `govulncheck ./...`, `helm lint`, rendered manifest assertions, and record proofs. Touches: internal/metrics/metrics_test.go, internal/api/api_test.go, internal/backup/service_test.go, internal/keyescrow/service_test.go, deploy/helm/templates/
      Proof: command exit=0 go test -race ./...
- [x] T5.2 Update module contexts, `docs/runbook.md`, `docs/argo.md` if needed, and changelog fragments for the shipped behavior. — Touches: docs/runbook.md, docs/argo.md, REPOSITORY_MAP.md, cmd/module-context/context.md, internal/module-context/context.md, internal/store/raft/module-context/context.md, deploy/helm/module-context/context.md, internal/api/module-context/context.md, internal/metrics/module-context/context.md, cmd/module-context/changelog/, internal/module-context/changelog/, internal/store/raft/module-context/changelog/, deploy/helm/module-context/changelog/, internal/api/module-context/changelog/, internal/metrics/module-context/changelog/
      Proof: docs docs/runbook.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T5.1
- AC-002 -> T2.2, T2.3, T5.1
- AC-003 -> T2.1, T5.1
- AC-004 -> T3.1, T3.2, T5.1
- AC-005 -> T4.1, T4.2
- AC-006 -> T5.1, T5.2

## Notes

- `internal/metrics` is a new module; add `module-context/context.md` and update `REPOSITORY_MAP.md` when it lands.
- Prometheus client dependency is allowed only for `/metrics` exposition; no agent/collector sidecar is added.
- TLS is terminated outside the chart; the chart only exposes the Service.

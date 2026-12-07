# Ops Hardening: Lifecycle, Metrics, Deploy and Release

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, cmd/module-context/context.md, internal/backup/module-context/context.md, internal/store/raft/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: graceful lifecycle for backup/key-escrow workers, Raft operational logs, Prometheus `/metrics`, optional PDB/NetworkPolicy, service-account token hygiene, TLS termination guidance, stable-only `latest` tags, image provenance/SBOM and multi-arch release builds.
- Out of scope: streaming/chunked snapshots and memory guards (separate data-format package), tracing/OTel, kind e2e automation.

## Goal

Operators can see whether the process is ready and how requests behave, can stop the backend without abandoning a running backup or escrow upload, and can deploy with a disruption budget, network isolation and explicit SA-token hygiene. Releases no longer move `latest` on prerelease tags and carry provenance/SBOM attestations for both images.

## Context

- `backup.Service.Start` and `keyescrow.Service.Start` spawn goroutines that `main` never waits for; `keyescrow` has no timeout.
- `raft.Config.LogOutput` is `io.Discard`, so leader/snapshot failures are invisible.
- The API has no `/metrics` endpoint and no request counters.
- The chart has no PDB/NetworkPolicy and mounts the default service-account token into the backend pod.
- `release.yml` pushes `latest` for every tag, including prereleases, and builds only `linux/amd64` without provenance/SBOM.
- The API is plain HTTP; TLS termination is external and documented but not templated.

## Requirements

- RQ-001 Backup and key-escrow services get a bounded `Close`/`Wait` path; shutdown waits for in-flight work and never leaks a goroutine.
- RQ-002 Raft logs are routed through a redacting `slog` writer at debug/warn; no secret values are logged.
- RQ-003 `GET /metrics` exposes Prometheus text for HTTP request count/duration, readiness/up and dropped audit events; it never exposes values or identities.
- RQ-004 The chart can render a PDB and a NetworkPolicy; the backend pod disables service-account token automounting.
- RQ-005 TLS termination is documented, and the chart exposes the service for an external TLS terminator without pretending to terminate TLS itself.
- RQ-006 Release images are built for `linux/amd64,linux/arm64` with provenance and SBOM; `latest` is updated only for stable tags.
- RQ-007 CI validates rendered manifests (kubeconform) and keeps existing go/helm/image jobs green.
- RQ-008 Existing tests, API behavior, audit and backup formats remain compatible.

## Non-Goals

- Streaming/chunked snapshot export and restore.
- Distributed tracing/OTel exporters.
- A kind e2e CI job (still manual).
- Chart-managed TLS certificates or an Ingress controller choice.

## Acceptance Criteria

### AC-001 Graceful worker shutdown

- **Given** a running backup or key-escrow operation
- **When** the process receives SIGTERM
- **Then** the service cancels and waits up to its timeout before exit, and no goroutine outlives the process.
- Evidence: lifecycle tests and a race-suite pass.

### AC-002 Observable process

- **Given** a running backend
- **When** an operator scrapes `/metrics`
- **Then** request counters/histograms, readiness/up and audit-drop counters are present and contain no secret values.
- Evidence: handler test parsing the exposition text.

### AC-003 Raft logs

- **Given** a Raft node
- **When** the node logs a warning/error
- **Then** it reaches the configured `slog` logger instead of `io.Discard`, without command payloads.
- Evidence: logger-writer test.

### AC-004 Deploy hardening

- **Given** the chart with PDB/NetworkPolicy enabled
- **When** it is rendered
- **Then** a PDB and a NetworkPolicy exist, and the backend pod has `automountServiceAccountToken: false`.
- Evidence: `helm template` assertions.

### AC-005 Release hygiene

- **Given** a prerelease tag
- **When** the release workflow runs
- **Then** no `latest` tag is moved; stable tags do move it; both images are multi-arch with provenance/SBOM.
- Evidence: workflow review plus `helm template`/CI checks.

### AC-006 Regression safety

- **Given** the full suite
- **When** the package is complete
- **Then** existing unit, contract, leak, restore, raft, audit and kind-e2e expectations still pass.
- Evidence: `go test -race ./...`, `go vet`, `staticcheck`, `govulncheck`, `helm lint`, `kubeconform`.

## Assumptions

- Operators run the backend behind a TLS terminator; the chart does not own certificates.
- Prometheus is available to scrape the cluster; `/metrics` is unauthenticated like `/healthz`.
- Multi-arch release builds run in GitHub Actions with buildx/QEMU.

## Open Questions

- none

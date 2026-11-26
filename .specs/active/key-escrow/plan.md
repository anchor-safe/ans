# Age-Encrypted Key Escrow Plan

## Phase Contract

Inputs: `spec.md`, `contracts/key-escrow.md`, existing backup/S3/config/API/UI/restore surfaces.
Outputs: implementation plan; no `data-model.md` (no store schema change).
Stop if: the escrow destination or key identity would require putting the private key on the server.

## Goal

Add an age-wrapped keyset escrow path that runs on the leader, stores ciphertext in a separate S3-compatible bucket, exposes status/run-now in Backups, and lets `restore --key-escrow` unwrap the key explicitly. The data-backup format, store schema and key-in-S3 prohibition stay unchanged.

## MVP Slice

- age wrap/unwrap + manifest + separate-bucket upload + status: AC-001 through AC-003.
- Explicit restore, admin UI and security evidence: AC-004 through AC-006.

## First Validation Path

1. `go test -race ./internal/keyescrow/ ./internal/restore/`.
2. Start compose with the `backup` profile, enable key escrow with a test age recipient, press **Escrow now**, and inspect `ans-key-escrow` in MinIO.
3. Run `restore --key-escrow` with the test identity, start the restored backend and read one value.
4. Confirm the data bucket credentials cannot read the escrow object and no key material appears in logs/UI.

## Scope

- New `internal/keyescrow` package for age wrapping, manifest, upload/status and fetch/unwrap.
- Config, admin API, Backups UI section, restore CLI flags, Helm/compose and docs.
- Reuse `backup.S3`, `backup.KeyFingerprint` and the data manifest's `key_sha256`.
- No store schema, data-backup format or running-server key fetch.

## Performance Budget

- Escrow runs in the background and does not gate readiness or request handling; the keyset is small.
- No API p99 change; a failed escrow is visible in status and retried manually or on the next startup.
- No unbounded buffering; age writes to a 0600 temp file and uploads that file.

## Implementation Surfaces

| Surface | Kind | Why |
|---|---|---|
| `internal/keyescrow/age.go` | new | Parse recipient and identity, wrap and unwrap with age. |
| `internal/keyescrow/manifest.go` | new | Manifest, checksum and fingerprint validation. |
| `internal/keyescrow/service.go` | new | Leader-only upload, idempotence, status and error mapping. |
| `internal/keyescrow/*_test.go` | new | Age, manifest, fake S3, idempotence and wrong-identity tests. |
| `internal/config/config.go` | modified | `key_escrow.*` settings, separate S3/credentials, redaction. |
| `internal/api/keyescrow.go`, `router.go` | new/modified | Admin status/run-now under the forward group. |
| `cmd/ans-backend/main.go` | modified | Wire the service and restore escrow flags. |
| `internal/restore/restore.go` | modified | Accept the key file produced by escrow; no escrow fetch in server mode. |
| `ui/src/api.ts`, `ui/src/pages/Backups.tsx`, `ui/src/api.test.ts` | modified | Escrow status/run-now section. |
| `deploy/helm/values.yaml`, `backend-statefulset.yaml` | modified | Separate escrow Secret/bucket/env and CA/insecure options. |
| `deploy/compose/docker-compose.yml` | modified | MinIO `ans-key-escrow` bucket for smoke. |
| `docs/runbook.md`, `docs/auth.md`, `docs/ui.md` | modified | Escrow setup, identity custody, restore and warning. |
| `go.mod` | modified | `filippo.io/age`. |

## Bootstrapping Surfaces

- `contracts/key-escrow.md` is the format authority; age wrapper and manifest land before S3/UI work.
- `internal/keyescrow` must exist before main can wire startup escrow or restore flags.
- No migrations; existing keysets and data backups are compatible.

## Architecture Impact

- Local: a background service and admin endpoints beside the backup service; restore gains an explicit unlock step.
- Cross-boundary: separate S3 bucket/credentials and an operator-held age identity.
- Compatibility: additive config/API/UI; data backups unchanged; escrow off by default.

## Acceptance Approach

- AC-001 -> age wrap + manifest + fake S3 upload; object inspection proves ciphertext and fingerprint.
- AC-002 -> separate config/client test and documented least-privilege policy; data credentials cannot read escrow.
- AC-003 -> service test with same/changed keyset; manifest fingerprint skip/update.
- AC-004 -> restore drill with escrow identity, `0600` key-out and wrong-identity negative.
- AC-005 -> API role matrix + browser; escrow status/run-now; audit; no secret material.
- AC-006 -> object/log/response scans and readiness test after escrow failure.
- AC-007 -> Helm lint/template, compose MinIO smoke and docs review.

## Data and Contracts

- Data model: **no change**.
- New external contract: `contracts/key-escrow.md` (age object, manifest, identity custody, access separation).
- Additive API: `GET /v1/key-escrow/status`, `POST /v1/key-escrow/run`; admin-only.
- Additive config: `key_escrow.*`; credentials from env/Secret; no key/identity in responses.

## Implementation Strategy

- DEC-001 age X25519 as the only wrapper
  Why: vendor-neutral, works offline and with any S3-compatible endpoint; the server needs only a public recipient.
  Tradeoff: the operator must custody the age identity; losing it makes escrow useless. KMS is a later backend.
  Affects: `internal/keyescrow`, `go.mod`, docs.
  Validation: age round-trip, wrong identity and tamper tests.

- DEC-002 Separate S3 client and credentials, same transport wrapper
  Why: key and data must not be compromised by one S3 credential; `backup.S3` already supports the required endpoint/TLS/SSE options.
  Tradeoff: duplicate config fields and a second secret; operators must provision two buckets.
  Affects: config, Helm Secret, compose, service.
  Validation: separate bucket/credential tests and policy review.

- DEC-003 Stable object path + fingerprint manifest
  Why: one current keyset; a manifest makes retries idempotent and restore verifiable.
  Tradeoff: rotation needs a versioned path later; v1 overwrites the stable object when the fingerprint changes.
  Affects: contract, service, restore.
  Validation: unchanged/change key tests.

- DEC-004 Leader-only startup/manual service; non-gating failure
  Why: one uploader avoids duplicates; escrow must not make the service unavailable.
  Tradeoff: followers rely on forwarding; startup before store identity is ready reports a retryable status.
  Affects: service, API forward group, main, status.
  Validation: leader-switch, single-flight and readiness tests.

- DEC-005 Explicit restore unlock, never automatic server fetch
  Why: the running server must not hold the age identity; restore is an operator action and needs the key only for the target.
  Tradeoff: an extra CLI flag and identity file; no one-click restore.
  Affects: `cmd/ans-backend`, `internal/restore`, docs.
  Validation: restore drill with `--key-escrow`, `--age-identity-file`, `--key-out`, wrong identity refused.

- DEC-006 Backups page section, no new route
  Why: escrow is part of the backup story; admins already look there.
  Tradeoff: the page grows; no separate nav item.
  Affects: `Backups.tsx`, `api.ts`, API.
  Validation: admin/non-admin browser and API tests.

- DEC-007 No rotation in v1
  Why: rotation is a separate cryptographic migration; escrow must first make the current key recoverable.
  Tradeoff: changed keysets overwrite the stable escrow object; historical key versions need a later feature.
  Affects: contract, service, docs.
  Validation: changed-key test documents the overwrite; rotation listed out of scope.

## Incremental Delivery

### MVP (First Value)

- Age wrap/unwrap + manifest + separate S3 upload/status + admin run-now.
- Covers AC-001, AC-002, AC-003, AC-005.
- Validate with unit/fake S3 tests and MinIO.

### Iterative Expansion

- Restore `--key-escrow` and wrong-identity drill: AC-004.
- Helm/compose/docs and security scans: AC-006, AC-007.
- Validate before calling the feature complete.

## Sequencing Notes

1. Contract + age wrapper + manifest.
2. Config + service + fake S3.
3. API + Backups section.
4. Restore unlock + drill.
5. Helm/compose/docs and security review.
- Escrow disabled by default; no behavior change until configured.
- Startup escrow runs after the store identity is available; manual run is always available to the admin.

## Risks

- Age identity loss makes escrow useless.
  Mitigation: docs require separate custody and a restore drill; status shows configured/missing; never store the identity in S3.
- Accidental reuse of the data bucket or credentials.
  Mitigation: separate config fields/key names, Helm Secret, fake access tests and policy docs.
- Startup before the Raft store identity exists.
  Mitigation: status error and manual retry; no readiness failure.
- Age dependency and format drift.
  Mitigation: pin the library, version the manifest, test wrap/unwrap and unknown formats.
- Escrow failure masks a real backup problem.
  Mitigation: separate status/last error and audit; readiness stays independent.
- Key change overwrites the stable object.
  Mitigation: documented rotation gap; a later version adds fingerprint-versioned paths.

## Rollout and Compatibility

- Disabled by default; additive config/API/UI; no schema or data-backup change.
- Separate bucket/Secret provisioned before enabling.
- No readiness gating; monitor status and logs.
- Restore without escrow continues to work with a manually supplied key file.

## Validation

- Unit: age round-trip, malformed recipient and identity, manifest, checksum, fingerprint, idempotence, wrong identity.
- API: admin/non-admin, status/run-now, audit, disabled state.
- UI: Backups escrow section at three widths, no key material, errors/disabled.
- Integration: MinIO separate bucket, `helm lint`, `go test -race`, `make ui-check`, restore drill.

## Constitution Compliance

- No conflicts: the private identity never reaches the server or S3; ciphertext-only escrow; backend remains the authorization boundary; audit covers manual runs; no store schema change.

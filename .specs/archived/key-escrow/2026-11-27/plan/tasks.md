# Age-Encrypted Key Escrow Tasks

## Phase Contract

Inputs: `spec.md`, `plan.md`, `contracts/key-escrow.md`.
Outputs: ordered escrow, restore and operations tasks with acceptance coverage.
Stop if: the private age identity would have to reach the server or S3.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/keyescrow/age.go, age_test.go, go.mod, go.sum | T1.1 |
| internal/keyescrow/manifest.go, manifest_test.go | T1.2 |
| internal/keyescrow/service.go, service_test.go | T1.3 |
| internal/config/config.go, config_test.go | T2.1 |
| internal/api/keyescrow.go, keyescrow_test.go, router.go, internal/keyescrow/service.go, cmd/ans-backend/main.go | T2.2 |
| ui/src/api.ts, api.test.ts, ui/src/pages/Backups.tsx | T3.1 |
| internal/keyescrow/fetch.go, fetch_test.go, internal/restore/restore.go, cmd/ans-backend/main.go | T4.1 |
| test/restore/key_escrow_test.go | T4.2 |
| deploy/helm/values.yaml, backend-statefulset.yaml, deploy/compose/docker-compose.yml | T5.1 |
| docs/runbook.md, docs/auth.md, docs/ui.md | T5.2 |
| internal/keyescrow/*_test.go, ui/src/pages/Backups.tsx | T5.3 |
| test/restore/key_escrow_test.go, docs/ui.md | T5.4 |

## Implementation Context

- MVP Goal: the leader escrows the age-wrapped keyset to a separate S3 bucket and an admin sees status/run-now; restore can explicitly unwrap it.
- Acceptance Boundaries: AC-001 through AC-007; age + service first, restore/UI/ops next.
- Key Rules: server holds only the public recipient; private age identity is restore-only; escrow bucket and credentials are separate from data backups; no key in S3; failures do not gate readiness.
- Data/Domain Invariants: `key_sha256` is the same fingerprint used by data backups; stable `<store-id>/master.key.age`; one current keyset; no store schema change.
- Contracts/Protocols: `contracts/key-escrow.md`; additive `GET /v1/key-escrow/status`, `POST /v1/key-escrow/run`; config `key_escrow.*`.
- Proof Signals: age/manifest unit tests, fake S3, API role tests, `make ui-check`, MinIO smoke, restore drill with wrong identity.
- Out of Scope: KMS/Vault, key rotation, automatic server key fetch, UI editing recipient or credentials, escrow in the data bucket.
- DEC-001 age; DEC-002 separate S3/credentials; DEC-003 stable path+manifest; DEC-004 leader-only non-gating; DEC-005 explicit restore unlock; DEC-006 Backups section; DEC-007 no rotation.
- Defaults: escrow disabled; no schedule (startup/manual); SSE inherited from the escrow S3 config.

## Phase 1: Age and Escrow Service

Goal: produce and verify an age-wrapped keyset before touching API/UI.

- [x] T1.1 Add age recipient and identity handling — parse X25519 recipient and identity, wrap the keyset to a 0600 temp file, unwrap only with a supplied identity, and reject malformed keys. Touches: internal/keyescrow/age.go, internal/keyescrow/age_test.go, go.mod, go.sum
      Proof: test internal/keyescrow/age_test.go
- [x] T1.2 Add the escrow manifest — format, age recipient, fingerprint, ciphertext checksum/size and validation are covered by tests. Touches: internal/keyescrow/manifest.go, internal/keyescrow/manifest_test.go
      Proof: test internal/keyescrow/manifest_test.go
- [x] T1.3 Implement the escrow service — fetch store id, wrap, upload ciphertext+manifest to the separate bucket, skip on matching fingerprint, single-flight and status/error mapping; fake S3 tests cover empty/unchanged/changed/failure. Touches: internal/keyescrow/service.go, internal/keyescrow/service_test.go
      Proof: test internal/keyescrow/service_test.go

## Phase 2: Config and API

Goal: make escrow configurable and operable without exposing the identity.

- [x] T2.1 Add escrow configuration — separate endpoint/bucket/prefix/region/TLS/CA/insecure/SSE, recipient, credentials from env/Secret, redaction and validation. Touches: internal/config/config.go, internal/config/config_test.go
      Proof: code internal/config/config.go
- [x] T2.2 Add admin escrow endpoints and startup wiring — status/run-now under the forward group, leader guard, audit, and best-effort startup after store identity; non-admin tests. Touches: internal/api/keyescrow.go, internal/api/keyescrow_test.go, internal/api/router.go, internal/keyescrow/service.go, cmd/ans-backend/main.go
      Proof: test internal/api/keyescrow_test.go

## Phase 3: UI

Goal: show escrow health where admins already look for backups.

- [x] T3.1 Add the Backups escrow section — status, public recipient and fingerprint, last result, Escrow now, disabled/error states; API client tests cover the endpoints. Touches: ui/src/api.ts, ui/src/api.test.ts, ui/src/pages/Backups.tsx
      Proof: code ui/src/pages/Backups.tsx

## Phase 4: Restore Unlock

Goal: make escrow useful only through an explicit operator action.

- [x] T4.1 Add `restore --key-escrow` — fetch the escrow object+manifest, verify checksum, unwrap with `--age-identity-file` to a new `--key-out` 0600 file, verify fingerprint, then call restore; wrong identity/tamper/existing key-out refused. Touches: internal/keyescrow/fetch.go, internal/keyescrow/fetch_test.go, internal/restore/restore.go, cmd/ans-backend/main.go
      Proof: test internal/keyescrow/fetch_test.go
- [x] T4.2 Prove the escrow restore path — fake/real S3 object → unlock → fresh data dir → start/read, with a wrong-identity negative. Touches: test/restore/key_escrow_test.go
      Proof: test test/restore/key_escrow_test.go

## Phase 5: Operations and Validation

Goal: ship the separate destination and prove the full recovery path.

- [x] T5.1 Add Helm and compose support — separate escrow Secret/bucket/recipient, env refs, CA/insecure options and `ans-key-escrow` MinIO bucket; no credentials or identity in ConfigMaps. Touches: deploy/helm/values.yaml, deploy/helm/templates/backend-statefulset.yaml, deploy/compose/docker-compose.yml
      Proof: code deploy/helm/values.yaml
- [x] T5.2 Document custody and recovery — age keygen, separate bucket/credentials, status/run-now, restore unlock and identity-loss warning. Touches: docs/runbook.md, docs/auth.md, docs/ui.md
      Proof: docs docs/runbook.md
- [x] T5.3 Run gates and browser pass — race tests, `make ui-check`, `helm lint`, MinIO escrow smoke, admin/non-admin Backups page and no key/identity leak. Touches: internal/keyescrow/service_test.go, ui/src/pages/Backups.tsx
      Proof: docs docs/ui/backups.png
- [x] T5.4 Record the escrow restore drill — escrow → wrong identity refusal → unlock → restore → start/read, with operator evidence. Touches: test/restore/key_escrow_test.go, docs/ui.md
      Proof: test test/restore/key_escrow_test.go

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.3, T5.3
- AC-002 -> T2.1, T2.2, T5.1, T5.3
- AC-003 -> T1.3, T2.2, T5.3
- AC-004 -> T4.1, T4.2, T5.4
- AC-005 -> T2.2, T3.1, T5.3
- AC-006 -> T1.1, T2.1, T4.1, T5.2
- AC-007 -> T5.1, T5.2, T5.3

## Notes

- Keep escrow disabled by default; every new surface is inert until configured.
- Never write the private age identity to the data dir, S3, logs or API responses.
- The escrow bucket is not the data bucket; use separate credentials even when the endpoint is the same.
- Do not add rotation in this feature; document the stable-object overwrite.

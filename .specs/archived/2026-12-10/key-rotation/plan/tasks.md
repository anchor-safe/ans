# Keyset rotation and retirement Tasks

## Phase Contract

Inputs: `spec.md`, module contexts for crypto, backup, restore, API, CLI and docs.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: a task cannot be mapped to an AC or a surface.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/crypto | T1.1, T1.2 |
| internal/backup, restore | T2.1, T2.2 |
| internal/api | T3.1, T3.2 |
| cmd/ans-backend | T4.1, T4.2 |
| docs, Helm, version | T5.1, T5.2 |
| tests, evidence | T6.1, T6.2 |

## Implementation Context

- MVP Slice: additive rotation, backup key-ID lineage, maintenance re-encrypt and safe retirement CLI.
- Key Rules: old keys stay until re-encrypt; backup manifest key IDs are a subset check; value routes freeze during re-encrypt; retirement checks live data and backup inventory.
- DEC-001: use Tink key IDs for backup lineage, not full keyset hashes for new manifests.
- DEC-002: re-encrypt through the leader; maintenance state is local to the serving leader, old keys remain for retry safety.
- DEC-003: keyset distribution is an operator step (rotate file, update Secret, restart all nodes).
- DEC-004: retirement is an explicit CLI check, not a background Kubernetes mutation.
- DEC-005: release target is 0.7.0.

## Phase 1: Crypto keyset

Goal: make keysets rotatable and inspectable without losing old keys.

- [x] T1.1 Add keyset handle/key-ID APIs, atomic additive rotation, retirement and ciphertext key-ID extraction. Touches: internal/crypto/crypto.go, internal/crypto/crypto_test.go
      Proof: test internal/crypto/crypto_test.go
- [x] T1.2 Keep existing encryption/decryption behavior and test old ciphertext after rotation/retirement. Touches: internal/crypto/crypto_test.go
      Proof: test internal/crypto/crypto_test.go

## Phase 2: Backup lineage and restore

Goal: keep old backups restorable after additive rotation.

- [x] T2.1 Add `key_ids` to backup manifests, populate them from the live keyset, and validate them. Touches: internal/backup/manifest.go, internal/backup/service.go, internal/backup/service_test.go, cmd/ans-backend/main.go
      Proof: test internal/backup/service_test.go
- [x] T2.2 Accept rotated keysets when all manifest key IDs are present; preserve legacy fingerprint verification. Touches: internal/backup/verify.go, internal/backup/verify_test.go
      Proof: test internal/backup/verify_test.go

## Phase 3: Maintenance re-encryption API

Goal: rewrite all live records under the new primary key without mixed-key corruption.

- [x] T3.1 Add admin key status and asynchronous re-encrypt endpoints, leader forwarding and maintenance freeze for value routes. Touches: internal/api/router.go, internal/api/keys.go
      Proof: code internal/api/keys.go
- [x] T3.2 Re-encrypt every project index and secret through the store under project locks, report progress/errors and audit the result. Touches: internal/api/keys.go, internal/api/keys_test.go
      Proof: test internal/api/keys_test.go

## Phase 4: Operator CLI

Goal: let an operator rotate/inspect/retire a keyset offline.

- [x] T4.1 Add `ans-backend key rotate` and `key info` with atomic file writes. Touches: cmd/ans-backend/main.go, cmd/ans-backend/key.go
      Proof: code cmd/ans-backend/key.go
- [x] T4.2 Add `key retire` with live-store and backup-manifest checks, legacy/unknown inventory requiring `--force`. Touches: cmd/ans-backend/key.go, cmd/ans-backend/key_test.go, cmd/module-context/context.md
      Proof: test cmd/ans-backend/key_test.go

## Phase 5: Docs and release

Goal: document the complete rotation ritual and ship metadata.

- [x] T5.1 Document rotate, Secret update, all-node restart, re-encrypt, backup lineage, retirement and failure handling. Touches: README.md, docs/runbook.md, internal/module-context/context.md, internal/api/module-context/context.md, cmd/module-context/context.md
      Proof: docs docs/runbook.md
- [x] T5.3 Brand key provisioning as `drop-anchor` in Helm jobs/RBAC and Compose services. Touches: deploy/helm/templates/drop-anchor-job.yaml, deploy/helm/templates/drop-anchor-rbac.yaml, deploy/compose/docker-compose.yml, deploy/compose/docker-compose.raft3.yml, docs/raft.md, docs/runbook.md, README.md, deploy/helm/module-context/context.md
      Proof: test test/helm/plugin-token-bootstrap.sh
- [x] T5.2 Bump chart/app/plugin/image versions to 0.7.0 and update examples. Touches: CONSTITUTION.md, deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: code deploy/helm/Chart.yaml

## Phase 6: Validation and close

Goal: prove the rotation and restore path, then close the package.

- [x] T6.1 Run Go/UI/chart checks and a local MinIO rotation drill with re-encrypt, old backup restore and retired-key refusal. Touches: .specs/active/key-rotation/evidence.md
      Proof: manual .specs/active/key-rotation/evidence.md
- [x] T6.4 Validate rotation, re-encryption and failover on the three-node Compose Raft cluster. Touches: .specs/active/key-rotation/proof/raft3.log, .specs/active/key-rotation/evidence.md
      Proof: manual .specs/active/key-rotation/proof/raft3.log
- [x] T6.3 Close audit evidence gaps: assert maintenance 503, verify secret ciphertext key ID, test live-key retirement refusal, and save the raw MinIO rotation log. Touches: internal/api/keys_internal_test.go, internal/api/keys_test.go, cmd/ans-backend/key_test.go, .specs/active/key-rotation/proof/rotation.log, .specs/active/key-rotation/evidence.md
      Proof: manual .specs/active/key-rotation/proof/rotation.log
- [x] T6.2 Align spec/tasks/changelogs and run `speckeep check`. Touches: .specs/active/key-rotation/spec.md, .specs/active/key-rotation/tasks.md, .speckeep/changelog/, internal/module-context/changelog/, internal/api/module-context/changelog/, cmd/module-context/changelog/, deploy/helm/module-context/changelog/, deploy/plugin/module-context/changelog/, test/module-context/changelog/
      Proof: manual .specs/active/key-rotation/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T4.1
- AC-002 -> T2.1, T2.2
- AC-003 -> T3.1, T3.2, T4.1, T6.3, T6.4
- AC-004 -> T1.1, T4.2, T6.1, T6.3, T6.4

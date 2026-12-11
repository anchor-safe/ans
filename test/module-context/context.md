# test — end-to-end proofs

## Purpose

Cross-package tests that prove the product promises rather than a single unit: no plaintext on disk, and a backup can actually be restored. They exist because unit tests cannot see the whole path.

## Responsibilities

- Owns: `leak` (plaintext never reaches disk, logs or audit), `restore` (backup/restore drill, negative case without the key), the kind e2e refresh rotation (`REFRESH=1`) the Anchorage kind e2e (`e2e-kind/anchorage/run.sh`) the Helm render checks under `test/helm/` and the
Compose Anchorage backup drill (`deploy/compose/anchorage-backup-smoke.sh`).
- Does not own: API semantics (see `internal/api` tests), crypto or storage unit tests.

## How it works

- `leak` builds a real stack — bbolt store, Tink keyring, chi API — on `httptest`, writes a unique marker, reads it back, then scans every file in the data directory, the captured server logs and the audit stream for the marker.
- `restore` starts a backend, writes a value, closes the store, copies the data directory and the key file into separate temporary locations, starts a second backend on the copies and reads the value.
- The negative restore case copies the data only and starts with a freshly generated key: the read must return `500 key_mismatch` and no value.
- Both tests fail closed: a missing marker or a missing error is a test failure.

## Key files

- `test/leak/leak_test.go` — plaintext leakage proof (`TestMarkerNeverReachesDiskLogsOrAudit`).
- `test/restore/restore_test.go` — backup/restore drill (`TestRestoreDrill`).
- `test/helm/argocd-cross-namespace.sh` — CMP ConfigMap/RBAC placement for same- and cross-namespace Argo CD.
- `test/helm/auth-password-render.sh` — password-auth Helm env wiring, off by default.
- `test/e2e-kind/run.sh` — plugin sync and `REFRESH=1` secret rotation/hard-refresh/audit path.

## Public contracts

These are acceptance proofs for `spec.md` criteria AC-002 and AC-008. If the storage format, key handling or audit schema changes, these tests must keep passing unchanged; weakening them hides a real regression.

## Dependencies

`internal/api`, `internal/audit`, `internal/crypto`, `internal/store/bbolt`.

## Consumed by

CI (`make verify`), the runbook restore drill, and reviewers checking that the encryption claim is real.

## Gotchas

- Close the store before copying its file; copying a live bbolt file is not a valid backup.
- Tests own their temporary directories; never point them at `./data` or `./devkeys`.
- Values in these tests are synthetic markers, never real secrets.
- `restore` relies on the key file remaining mode `0600`; a looser copy is rejected on purpose.

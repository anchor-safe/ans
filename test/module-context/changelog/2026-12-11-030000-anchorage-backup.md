### 2026-12-11 — Anchorage backup drill

- Added `deploy/compose/docker-compose.anchorage-backup.yml` (MinIO + Anchorage) and `anchorage-backup-smoke.sh`.
- The drill backs up data, wipes the Anchorage volume, restores the envelope from S3, exports the keyset, restores the snapshot and reads the value.
- Extended the Helm render checks for the backup environment and added `make anchorage-backup-smoke`.

Card: anchorage-backup

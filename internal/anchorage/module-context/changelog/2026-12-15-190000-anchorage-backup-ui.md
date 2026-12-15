### 2026-12-15 — Anchorage envelope backup visibility

- Added `BackupLister`/`S3Backup.List` metadata for envelope objects and `Service.ListBackups`; object bytes are never read.
- Added authenticated `GET /v1/anchorage/backups` returning `{objects}` or `503 backup_disabled` when no backup sink is configured.
- `BackupNow` now returns the shared `ErrBackupNotConfigured` sentinel.

Card: anchorage-backup-ui

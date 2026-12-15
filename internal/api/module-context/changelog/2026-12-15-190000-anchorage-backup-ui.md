### 2026-12-15 — Anchorage admin proxy routes

- Added admin-only `GET /v1/anchorage/status` and `GET /v1/anchorage/backups`; missing Anchorage returns `{"enabled":false}` for status and `503 not_ready` for list.
- Routes proxy the configured Anchorage service and return `503 not_ready` when unavailable; responses contain only state/version/backup timestamps/object metadata.

Card: anchorage-backup-ui

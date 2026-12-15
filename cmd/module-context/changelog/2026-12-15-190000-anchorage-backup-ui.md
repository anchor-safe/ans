### 2026-12-15 — Anchorage admin client wiring

- `ans-backend` builds `anchorageAdminClient` when `--key-source=anchorage` and passes it to `api.New`.
- Client reuses the configured Anchorage URL/token/CA, reads `/v1/anchorage/status` and `/v1/anchorage/backups`, and maps `backup_disabled` to the API sentinel.

Card: anchorage-backup-ui

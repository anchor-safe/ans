### 2026-12-11 — Anchorage envelope backup values

- Added `anchorage.backup` with endpoint/bucket/prefix/region/path-style/secure/SSE and an existing credentials Secret.
- The statefulset fails to render without an endpoint/bucket/Secret and passes the values as `ANS_ANCHORAGE_BACKUP_S3_*`.

Card: anchorage-backup

### 2026-12-11 — Envelope backup

- Added an S3 sink for the encrypted envelope: `latest.json` plus timestamped copies, uploaded on init/rotation/import and startup.
- Backup failures are recorded in status and never roll back the local save.
- Added `restore-envelope` and envelope validation; the passphrase remains required.

Card: anchorage-backup

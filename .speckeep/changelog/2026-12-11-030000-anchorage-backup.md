### 2026-12-11 — Anchorage envelope backup and Compose drill

- The encrypted Anchorage envelope is uploaded to S3 on init/rotation/startup, with `latest.json` and timestamped copies.
- Added restore-envelope for file stores and documented the Kubernetes Secret restore; the passphrase stays offline.
- A Compose drill proves backup → wipe → envelope restore → keyset export → data restore → read.

Card: anchorage-backup

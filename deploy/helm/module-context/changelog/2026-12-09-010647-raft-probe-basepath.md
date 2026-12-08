### 2026-12-09 — Base path in Raft probes

- `--raft-probe-urls` now includes the configured `basePath`, so a fresh
  `/ans` install can reach `/ans/v1/cluster` and bootstrap.
- Root installs keep the previous URLs.
- Chart/app and image tags moved to 0.4.1 for the release.

Card: raft-probe-basepath

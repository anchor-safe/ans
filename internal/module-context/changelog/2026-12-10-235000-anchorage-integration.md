### 2026-12-10 — Anchorage key source configuration

- Added `key-source`, `anchorage-url`, `anchorage-token`, `anchorage-token-file` and `anchorage-ca` with validation and redacted logging.
- `key-source=anchorage` still requires `key-file` as the destination for the fetched keyset; the chart points it at a memory-backed volume.

Card: anchorage-integration

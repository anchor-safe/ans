### 2026-12-08 — Schema-3 snapshot streaming

- Added a shared writer that emits the existing `schema`, `meta`, `projects`,
  `secrets`, `identities`, `audit` and `app_refs` JSON from one bbolt read
  transaction without building `backup.Document`.
- Card: ans-snapshot-streaming

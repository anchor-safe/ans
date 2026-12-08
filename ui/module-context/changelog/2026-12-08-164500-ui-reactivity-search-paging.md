### 2026-12-08 — Live refresh, search and pagination

- Added a refresh bus: `invalidate()` after a mutation makes every mounted
  `useApi` consumer refetch, so project/secret lists, counts and metadata update
  without F5.
- Added project and secret search with client-side pagination, page reset on a
  new query and clamped pages when results shrink.

Card: ui-reactivity-search-paging

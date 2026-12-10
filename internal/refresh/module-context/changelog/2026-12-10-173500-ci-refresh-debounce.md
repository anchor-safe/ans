### 2026-12-10 — Refresh debounce and CI lint

- A committed change now waits for `argocd.refresh.debounce`; repeated changes for the same application reset the pending due time and coalesce into one refresh.
- Existing debounce regression test remains the guard for the burst case.

Card: ci-staticcheck-refresh

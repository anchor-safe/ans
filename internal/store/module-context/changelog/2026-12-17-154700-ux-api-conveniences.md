### 2026-12-17 — Generic usage records in the reference index

- Extended `AppRef` with optional `kind`, `owner` and `registered_by`; legacy records read as `argocd`.
- Kept legacy/argocd keys unchanged and kind-prefixed non-argocd keys so existing buckets/backups remain compatible.

Card: ux-api-conveniences

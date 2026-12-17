### 2026-12-17 — Generic usage keys remain index-compatible

- No bucket or key-layout change: generic usages reuse `app_refs`/`field_refs` with kind-prefixed source keys handled by `store.AppRef.Key()`.
- Verified legacy Argo records and non-argocd kinds coexist through the reference-store contract tests.

Card: ux-api-conveniences

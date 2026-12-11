### 2026-12-11 — Readiness uses the base path

- The UI reads `<basePath>/readyz`, matching a deployment published only under `/ans/`.
- Vite proxies `/readyz` and `/healthz` for local development.

Card: argocd-cmp-cross-namespace

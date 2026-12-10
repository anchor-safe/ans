### 2026-12-11 — Argo CD cross-namespace render checks

- Added `test/helm/argocd-cross-namespace.sh` covering same-namespace, cross-namespace, `existingSecret` and the fail-closed case.
- Wired it into `make helm-lint` and the CI Helm job.

Card: argocd-cross-namespace

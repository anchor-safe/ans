Purpose: Self-hosted project/env/secret Kubernetes/GitOps store.

Non-negotiables:
- MUST keep keyset only in ans-backend; clients/Git never hold it.
- MUST authorize value operations; deny by default; tokens hash-only.
- MUST fail closed on unresolved references; never empty or literal.
- MUST NOT leak plaintext to Git, logs, audit, Raft, or Secrets.
- MUST use schema 4; reject schemas 1–3.

Stack/Architecture:
- Go backend; 3-node Raft+bbolt; Tink AES-256-GCM; env AAD.
- React/Vite UI; Cobra CLI/CMP.
- Helm; Compose dev; S3 backups.

Checks:
- make verify && make ui-check && make helm-lint && test/helm/plugin-token-bootstrap.sh

Workflow/DoD:
- Docs and module changelog follow behavior changes.
- Generated ui/dist, bin, dist, data, devkeys untouched.

Branching: one feature/<slug> or do task per change.
Languages: docs=en, agent=en, comments=en

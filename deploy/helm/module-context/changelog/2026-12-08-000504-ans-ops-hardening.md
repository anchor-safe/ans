### 2026-12-08 — Deploy hardening and release hygiene

- Added optional PDB/NetworkPolicy templates and disabled service-account token
  automounting on the backend pod; TLS termination stays external.
- Release builds are multi-arch with provenance/SBOM; `latest` moves only for
  stable tags; CI validates rendered manifests with kubeconform.
- Card: ans-ops-hardening

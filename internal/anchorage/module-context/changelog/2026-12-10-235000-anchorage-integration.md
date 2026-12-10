### 2026-12-10 — Kubernetes Secret store and bootstrap

- Added `KubeStore`: one Secret, create/update with `resourceVersion`, in-cluster service account credentials and a Role restricted to the envelope name.
- Added `cast-off --init` (create when empty) and the `X-Ans-Anchorage-Version` response header used by the backend fetch.
- No change to the envelope format or the moored/underway semantics.

Card: anchorage-integration

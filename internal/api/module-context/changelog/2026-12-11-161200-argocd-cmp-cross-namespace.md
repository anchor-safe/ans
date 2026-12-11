### 2026-12-11 — Health and readiness under basePath

- `/healthz` and `/readyz` answer both at the root and under `basePath`.
- Root paths remain for kubelet and cluster probes; prefix paths serve clients behind a prefix-only proxy.

Card: argocd-cmp-cross-namespace

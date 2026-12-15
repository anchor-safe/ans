# deploy/helm — Anchor Safe chart

## Purpose

Install the backend/Raft StatefulSet, token/key/peer TLS Secrets, optional
PDB/NetworkPolicy, the optional Anchorage keyset custody service and the CMP
ConfigMap/repo-server patch. The backend pod disables service-account token
automounting; TLS is terminated outside the chart.

## Responsibilities

- Owns: chart values, StatefulSet/service/drop-anchor key job, optional Anchorage
  Deployment/Service/token/RBAC/PDB/NetworkPolicy, CMP ConfigMap, repo-server
  patch, refresh configuration/token/CA wiring.
- Does not own: the CMP sidecar image contents or Argo CD itself.

## How it works

- `values.yaml` controls images, Raft, persistence, backup (including opt-in
  retention), escrow, `auth.password` and `argocd`: plugin image/helm
  credentials plus `argocd.refresh` (including `sync`, default true).
  `auth.password` is off by default and wires `ANS_AUTH_PASSWORD_*`; it never
  creates a Secret or cookie. The production example enables it.
- `backend-statefulset.yaml` passes `ANS_ARGOCD_*` env for refresh/sync and
  mounts an optional Argo CA Secret. With `anchorage.enabled=true` it skips
  `copy-key` and `drop-anchor`, uses a memory-backed `/keys`, mounts the token
  Secret and passes `--key-source=anchorage`, `--anchorage-url` and
  `--anchorage-token-file`.
- Argo CD integration supports a cross-namespace install: `argocd.namespace`
  points at the repo-server namespace, the bootstrap Job writes the scoped
  plugin token there with a narrow Role/RoleBinding, and the patch and CMP
  ConfigMap are created in that namespace. `argocd.pluginToken.existingSecret` covers an externally
  managed token. Same-namespace output is unchanged.
- `anchorage-*.yaml` deploys a two-replica Anchorage StatefulSet, a headless
  Service for peer tow, a ClusterIP Service for consumers, a generated token
  Secret, a Role restricted to the envelope Secret, an optional PDB and an
  ingress-only NetworkPolicy. Replicas receive a `--peers` list built from the
  headless DNS names so a restarted replica takes a tow.
- `anchorage.backup` uploads the encrypted envelope to S3 on init/rotation/
  startup; `existingSecret` supplies the credentials and the container gets
  `ANS_ANCHORAGE_BACKUP_S3_*`.
- Anchorage runs with `automountServiceAccountToken: false` and a projected
  token/CA under `/run/secrets`; its container root stays read-only. The memory
  limit defaults to 512Mi because Argon2id needs about 64MiB plus headroom.
- `repo-server-patch.yaml` adds the `ans-plugin` sidecar, Helm home, credential
  Secret mount and optional CMP fields.
- With `anchorage.enabled=true` the backend gets a `/healthz` startup probe
  (600s budget) so liveness does not restart it while Anchorage is moored.
- `plugin-token-bootstrap.yaml` optionally creates/rotates a scoped ans identity
  and writes `<fullname>-plugin-token`; `plugin-token-rbac.yaml` grants the Job
  Secret access.

## Key files

- `values.yaml`, `templates/backend-statefulset.yaml`.
- `templates/backend-statefulset.yaml`, `templates/backend-service.yaml`.
- `templates/ingress.yaml`, `templates/httproute.yaml` — optional exposure.
- `templates/cmp-configmap.yaml`, `templates/repo-server-patch.yaml`.
- `templates/anchorage-deployment.yaml`, `anchorage-rbac.yaml`,
  `anchorage-token-secret.yaml`, `anchorage-service.yaml`,
  `anchorage-networkpolicy.yaml`, `anchorage-pdb.yaml`.
- `templates/NOTES.txt`, `_helpers.tpl`.

## Contracts

- Chart defaults point at `ghcr.io/anchor-safe`.
- `anchorage.enabled` defaults to `false`; enabling it requires one manual
  `ans anchorage cast-off --init`, there is no auto-unseal.
- The envelope Secret is created by Anchorage at runtime and is deliberately not
  owned by Helm.
- Refresh is disabled by default; enabling requires `argocd.refresh.url` and
  `argocd.refresh.existingSecret`. `argocd.refresh.sync` defaults to true and
  renders `ANS_ARGOCD_REFRESH_SYNC`; `syncTimeout` defaults to `5m` and renders
  `ANS_ARGOCD_REFRESH_SYNC_TIMEOUT`; set sync false for refresh-only behavior.
- The Argo token needs `applications, get` and (when sync is enabled)
  `applications, sync`; CA is optional.
- `argocd.pluginToken.bindings` maps `project`, `project/env` or
  `project/env/secret` scopes to `viewer`/`editor`; a project binding covers all
  environments.
- `argocd.pluginToken.bootstrap` is off by default. When on, the repo-server
  patch reads `<fullname>-plugin-token` instead of the root token; apply the
  patch after the bootstrap Job creates it.
- The bootstrap Job keeps an existing token when `/v1/me` returns 200, retries
  transient errors, and rotates only on a definite 401 or a missing/foreign
  identity. It fails without rewriting the Secret when validation stays
  inconclusive, because the running sidecar still uses the old token.
- A planned rotation (`rotateOnUpgrade: true`) still requires restarting the
  repo-server so the sidecar reads the new Secret.
- The CMP ConfigMap has no discovery rule. Applications select the plugin with
  `plugin.name: ans`; there is no marker file to add to a source.
- `basePath` is optional; when set, the backend/UI and the sidecar
  `ANS_BACKEND` use it, while health/metrics remain at the root.
- Raft probe URLs must include `basePath`; the backend appends `/v1/cluster`, so a
  fresh `/ans` install without the suffix never bootstraps.
- Ingress/HTTPRoute are opt-in; the chart never creates a Gateway, certificate
  or DNS record. Empty HTTPRoute backend name/port defaults to the chart Service.

## Gotchas

- Install into the Argo namespace when the plugin/refresh is enabled.
- Re-apply the repo-server patch after every Argo upgrade.
- Private GHCR packages need public packages or image pull secrets (not a chart
  value yet).

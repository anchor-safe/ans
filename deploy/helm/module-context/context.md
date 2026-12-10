# deploy/helm — Anchor Safe chart

## Purpose

Install the backend/Raft StatefulSet, token/key/peer TLS Secrets, optional
PDB/NetworkPolicy and the CMP ConfigMap/repo-server patch. The backend pod
disables service-account token automounting; TLS is terminated outside the
chart.

## Responsibilities

- Owns: chart values, StatefulSet/service/drop-anchor key job, PDB/NetworkPolicy, CMP
  ConfigMap, repo-server patch, refresh configuration/token/CA wiring.
- Does not own: the CMP sidecar image contents or Argo CD itself.

## How it works

- `values.yaml` controls images, Raft, persistence, backup (including opt-in
  retention), escrow and `argocd`: plugin image/helm credentials plus
  `argocd.refresh`.
- `backend-statefulset.yaml` passes `ANS_ARGOCD_*` env for refresh and mounts an
  optional Argo CA Secret.
- `repo-server-patch.yaml` adds the `ans-plugin` sidecar, Helm home, credential
  Secret mount and optional CMP fields.
- `plugin-token-bootstrap.yaml` optionally creates/rotates a scoped ans identity
  and writes `<fullname>-plugin-token`; `plugin-token-rbac.yaml` grants the Job
  Secret access.

## Key files

- `values.yaml`, `templates/backend-statefulset.yaml`.
- `templates/backend-statefulset.yaml`, `templates/backend-service.yaml`.
- `templates/ingress.yaml`, `templates/httproute.yaml` — optional exposure.
- `templates/cmp-configmap.yaml`, `templates/repo-server-patch.yaml`.
- `templates/NOTES.txt`, `_helpers.tpl`.

## Contracts

- Chart defaults point at `ghcr.io/anchor-safe`.
- Refresh is disabled by default; enabling requires `argocd.refresh.url` and
  `argocd.refresh.existingSecret`.
- The Argo token needs only `applications, get`; CA is optional.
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

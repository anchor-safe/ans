# Production deployment

This is the go-live profile for a self-hosted Anchor Safe installation. It
assumes one Kubernetes cluster, a three-node Raft backend, Argo CD in its own
namespace and Anchorage for keyset custody. Read
[quickstart.md](quickstart.md) first; this page covers what changes when the
installation matters.

## What "production" means here

Minimum viable production profile:

- 3 backend replicas on 3 nodes, each with its own PVC; `pdb.enabled=true`.
- `networkPolicy.enabled=true`; only Argo CD and the ingress controller reach
  the backend.
- TLS terminates in front of the backend; the Service is never exposed directly.
- Backups, escrow and retention are on, and a restore has been proven.
- The root token is break-glass only; people use local users or OIDC, and CI
  uses scoped identities.
- Audit events leave the cluster to a SIEM, and the alerts below are wired.
- The image is pinned by digest, not by a mutable tag.

Anchor Safe is pre-1.0. Schema 4 has **no migration path**: plan upgrades as a
fresh install and data rebuild unless the release notes say otherwise.

## Install order with Anchorage

The plugin-token bootstrap Job waits for the backend, and the backend waits for
Anchorage. A single install would block until Helm times out.

```bash
# 1. Install everything except the Argo CD integration.
helm upgrade --install ans deploy/helm -n ans \
  -f deploy/helm/values-production.example.yaml \
  --set argocd.enabled=false

# 2. Cast off Anchorage once (passphrase stays offline).
POD=$(kubectl -n ans get pod -l app.kubernetes.io/component=anchorage \
  -o jsonpath='{.items[0].metadata.name}')
read -rsp "Anchorage passphrase: " PASSPHRASE; echo
printf '%s\n' "$PASSPHRASE" | kubectl -n ans exec -i "$POD" -- \
  ans --backend http://127.0.0.1:8090 \
  --token-file /run/secrets/anchorage-token \
  anchorage cast-off --init

# 3. Enable the Argo CD integration in the second pass.
helm upgrade ans deploy/helm -n ans \
  -f deploy/helm/values-production.example.yaml
```

Then apply the repo-server patch and restart the repo-server as described in
[argo.md](argo.md). Re-apply the patch after **every** Argo CD upgrade; Helm does
not own it.

## Identity and access

- Rotate the generated root token immediately and keep it in a vault as
  break-glass. It never expires and cannot be revoked through the API.
- For people, enable `auth.password.enabled` and create one local user per
  person in **Access → Users**; each user is linked to one identity. For larger
  teams, prefer OIDC (a later release) because password auth has no MFA.
- Create one identity per CI system with the narrowest bindings.
- Avoid `defaultViewer` unless the identity really must read every project.
- Give the Argo CD plugin its own scoped identity (`argocd.pluginToken`).
- Audit denies and allows; ship them off-cluster (see below).
- Password sessions last 12 hours by default; password change, reset and disable
  revoke them. There is no self-service reset or MFA for local users.

## Backup, escrow and disaster recovery

Enable all three, in different buckets:

- `backup.enabled` — encrypted logical snapshots for data restore.
- `anchorage.backup.enabled` — encrypted keyset envelope for Anchorage restart.
- `keyEscrow.enabled` — age-encrypted keyset in a separate bucket; requires the
  private age identity offline.

Recommended starting policy: `maxSnapshots=30`, `maxAge=2160h`,
`minSnapshots=2`. Credentials Secrets must contain `access-key` and `secret-key`
and must not live in the same bucket as the data they protect.

Suggested objectives for an internal installation:

| Objective | Target |
|-----------|--------|
| RPO | 24 h with the daily snapshot; lower only with more frequent snapshots |
| RTO | 1–2 h after a tested restore |
| Restore proof | before go-live and quarterly |

Restore drill on a real cluster (never into the live PVC):

```bash
kubectl create namespace ans-restore-drill
# Copy the key Secret, backup credentials and the latest object key into a Job
# that runs:
ans-backend restore \
  --from s3://ans-backups/<cluster>/<date>/<object>.snapshot.json.gz \
  --data-dir /data --raft --key-file /keys/master.key \
  --s3-endpoint s3.example.com
# Start a throwaway backend on that data directory, read one secret, then delete
# the namespace.
```

Record the snapshot ID, duration, restored store/cluster ID and the value read.
A backup that has never been restored is only a hypothesis. The 0.7.0 line was
drilled this way on k3s: a daily snapshot was restored into an emptyDir, a
single-node backend bootstrapped on it and returned the expected secret value,
without touching the live PVC.

## Observability

The backend exposes `/metrics` at the root (outside `basePath`). Scrape it and
alert on [../deploy/observability/ans-alerts.yaml](../deploy/observability/ans-alerts.yaml).

Minimum alerts:

- `ans_ready == 0` for 5 minutes,
- `ans_up == 0`,
- any increase of `ans_audit_dropped_total`,
- 5xx ratio above 5% for 10 minutes,
- p99 above 2 s for 10 minutes,
- failed backup Jobs,
- repeated backend restarts.

Audit events are JSON lines on stdout and in the replicated audit log. Collect
container stdout with the cluster's log agent (Fluent Bit, Vector, Promtail),
keep only the `ans` namespace, and forward to the SIEM. Do not forward the root
token Secret or any Secret contents; audit is value-free by design.

## Upgrades and rollback

1. Read the release notes and check the storage schema.
2. Pin the new image by digest in the values file.
3. Run a restore drill against the current snapshot.
4. Upgrade during a maintenance window; Raft rolls one pod at a time.
5. Verify `/ans/readyz`, quorum and a read/write before closing the window.
6. Re-apply the repo-server patch after Argo CD upgrades and restart the
   repo-server when the CMP config changes.

Rollback is a restore from the pre-upgrade snapshot, not a downgrade of the data
directory. Keep the previous chart version and image digest available.

## Known limits

- No SSO/OIDC or MFA; authentication is bearer tokens only.
- No built-in TLS or rate limiting; put a hardened ingress in front.
- One Argo CD instance per installation.
- No schema migration; schema 1–3 data is rejected.
- Coarse RBAC: project, environment or secret; no per-field roles.
- The repo-server patch is manual and must be re-applied after Argo upgrades.

## Support

Community support through GitHub issues. Security reports follow
[SECURITY.md](../SECURITY.md). There is no commercial SLA in this repository.

## Go-live checklist

- [ ] Image pinned by digest; release artifacts verified.
- [ ] Root token rotated and stored offline; scoped identities issued.
- [ ] TLS enforced; direct Service access blocked.
- [ ] `pdb` and `networkPolicy` enabled.
- [ ] Backup, Anchorage envelope backup and escrow enabled with separate buckets.
- [ ] Retention configured and a restore drill passed on this cluster.
- [ ] Anchorage cast off and the cold-start runbook tested.
- [ ] Alerts wired; audit logs reaching the SIEM.
- [ ] Upgrades and rollback rehearsed, including the Argo CD patch step.

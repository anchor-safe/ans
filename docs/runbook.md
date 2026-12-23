# Anchor Safe Runbook

Operational procedures for the current build: a backend process backed by bbolt or a three-node Raft cluster, one Tink keyset, scoped identities and the embedded UI. Commands that differ between compose and Kubernetes are called out; use the chart namespace in place of the compose project where relevant.

## Health endpoints

| Endpoint | Auth | Meaning |
|---|---|---|
| `GET /healthz` | none | process is alive; never checks dependencies |
| `GET /readyz` | none | `200 ready` or `503 not_ready` with a `reason` |

| `reason` | Meaning | Action |
|---|---|---|
| `key_missing` | keyset could not be loaded | fix path or permissions; restore the key backup if lost |
| `key_mismatch` | loaded key cannot decrypt stored data | restore the matching key; never delete the data file |
| `store_unavailable` | data file cannot be read | check the volume and file permissions |

## Startup key

A normal backend start loads the existing key and exits non-zero if it is
missing or unreadable; it never generates a replacement. Create the key once
with:

```bash
ans-backend --init-key --key-file /path/to/master.key
```

The Helm chart's pre-install `drop-anchor` Job does this for Kubernetes; Compose uses
`devkeys/master.key`. A missing key is a deliberate fail-fast, not a reason to
delete the data file.

## Local password login

Password auth is off unless `auth.password.enabled=true` (Helm) or
`ANS_AUTH_PASSWORD_ENABLED=true` (backend). It issues ordinary bearer sessions,
so token CLI/plugin flows are unchanged.

- Admins create users in **Access → Users**; the temporary password is shown once.
- `auth_login` allow/deny events are audited without passwords or hashes.
- A locked account is visible in the UI as `locked`; an admin reset clears the
  lockout and revokes sessions.
- Five failures by default lock the account for 15 minutes across replicas;
  per-process limits add a first line of defence.
- If the password is lost, reset it. There is no email recovery.
- `password_change_required` means the temporary password is still active; use
  the Password page or `POST /v1/auth/password`.

Disable password auth with `auth.password.enabled=false`; existing users and
sessions remain in the store but login stops working. Token auth is unaffected.

## Request and write behavior

- The API server enforces a 5s header timeout, 30s read timeout, 60s write
  timeout, 120s idle timeout and 64 KiB header limit; handlers also run with a
  30s context deadline.
- Project/environment/secret writes serialize per project. Reads do not take the write lock.
- Project, environment, secret and identity data mutations are committed atomically with
  their audit event. An audit failure rolls the mutation back and returns
  `503 not_ready`.
- Cluster membership, backup and key-escrow actions audit best-effort: success
  means the effect happened even if the audit sink is unavailable.
- `/readyz` requires a known Raft leader; a follower is ready only while it
  knows the leader URL.

## Metrics and lifecycle

- Production alert rules live in `deploy/observability/ans-alerts.yaml`; the
  go-live checklist is in [production.md](production.md).
- `GET /metrics` exposes Prometheus text: `ans_http_requests_total`,
  `ans_http_request_duration_seconds`, `ans_ready`, `ans_up` and
  `ans_audit_dropped_total`. It is unauthenticated like `/healthz`; keep it on
  the private network and never add secret labels.
- On SIGTERM the backend drains HTTP, cancels and waits for a running backup or
  key-escrow upload (30s bound), then closes the store.
- Enable `pdb.enabled` for a three-node cluster so voluntary disruptions keep
  quorum. Enable `networkPolicy.enabled` to allow ingress only from the release
  namespace (or extra namespaces via `networkPolicy.extraNamespaceSelector`).
- The backend pod does not mount a service-account token. TLS is terminated
  outside the chart; do not expose the plain-HTTP Service directly.

## Base path

Set `basePath: /ans` to serve the UI and API under one runtime prefix without an
Ingress rewrite:

```yaml
basePath: /ans
```

The UI is available at `/ans/`, the API at `/ans/v1`, and client-side routes
under `/ans/...`. `/healthz` and `/readyz` answer both at the root (kubelet
probes, cluster health) and under the prefix (`/ans/healthz`, `/ans/readyz`),
so a proxy that exposes only `/ans/` still works; `/metrics` stays at the root
for scraping. The chart passes the prefix to the backend and to the
repo-server sidecar (`ANS_BACKEND=.../ans`), so `ans generate` uses the same
path. External CLI users set `--backend https://host/ans`. Empty `basePath`
keeps the previous root behavior.

## Exposure

The chart creates a ClusterIP Service by default. Optional Ingress and Gateway
API HTTPRoute values expose it without changing the Service:

```yaml
ingress:
  enabled: true
  className: nginx
  annotations: {}
  hosts:
    - host: ans.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - secretName: ans-tls
      hosts: [ans.example.com]
```

```yaml
httpRoute:
  enabled: true
  parentRefs:
    - name: public
      namespace: gateway-system
  hostnames: [ans.example.com]
  rules:
    - matches:
        - path:
            type: PathPrefix
            value: /
      backendRefs:
        - name: ""
          port: 0
```

`name: ""` and `port: 0` default to this chart's Service and `service.port`.
The chart does not create a Gateway, certificate or DNS record; the Gateway API
CRDs and an Ingress/Gateway controller must already exist. The API is plain HTTP
behind the terminator. When `basePath` is set, use it as the path (`/ans`) and do
not add a rewrite filter; the backend serves that prefix itself.

## Backup

The store is useless without its key, and the key is useless without the store. Back them up **separately**.

```bash
# 1. stop writes so the bbolt file is consistent
docker compose -f deploy/compose/docker-compose.yml stop backend

# 2. data: keep in the normal backup system
tar -czf "ans-data-$(date +%F).tgz" data/

# 3. key: keep in a different system (password manager, offline media, KMS escrow)
tar -czf "ans-key-$(date +%F).tgz" devkeys/master.key

docker compose -f deploy/compose/docker-compose.yml start backend
```

Notes:

- Do not copy `data/store.db` while the backend is running and writing. Stop it first; downtime is seconds and the API fails closed meanwhile.
- Snapshots stream records from one bbolt read transaction into gzip; the full
  store is not held in memory. S3 upload reads the completed temp file after
  the transaction closes.
- Restore decompresses the whole document and enforces `--max-bytes` (default
  1 GiB) before importing; raise it only when the restore host has memory for
  the store.
- Never commit the key. `devkeys/` is git-ignored; keep it that way.
- Storing the data backup and the key backup in the same bucket makes both encryption and backup pointless.

### S3-compatible automated backups

The backend can write consistent logical snapshots to an S3-compatible endpoint without stopping writes. Configure it through flags, YAML or environment; credentials are environment/Secret only:

```bash
ANS_BACKUP_ENABLED=true
ANS_BACKUP_S3_ENDPOINT=minio.example:9000
ANS_BACKUP_S3_BUCKET=ans-backups
ANS_BACKUP_S3_REGION=us-east-1
ANS_BACKUP_S3_PREFIX=ans-backups
ANS_BACKUP_S3_PATH_STYLE=true
ANS_BACKUP_S3_SECURE=true
ANS_BACKUP_S3_SSE=AES256
ANS_BACKUP_S3_CA_FILE=/etc/ans/s3-ca/ca.crt
ANS_BACKUP_S3_INSECURE_SKIP_VERIFY=false
ANS_BACKUP_S3_ACCESS_KEY=...
ANS_BACKUP_S3_SECRET_KEY=...
ANS_BACKUP_SCHEDULE="0 2 * * *"
ANS_BACKUP_TIMEOUT=15m
ANS_BACKUP_RETENTION_MAX_SNAPSHOTS=30
ANS_BACKUP_RETENTION_MAX_AGE=2160h
ANS_BACKUP_RETENTION_MIN_SNAPSHOTS=2
```

Prefer `ANS_BACKUP_S3_CA_FILE` for an internal CA. If the internal certificate still fails library validation, `ANS_BACKUP_S3_INSECURE_SKIP_VERIFY=true` is an explicit escape hatch: it disables certificate and hostname verification, removes MITM protection, and is visible in the redacted startup config. Never enable it for a public endpoint.

- The Raft leader runs the schedule; followers forward a manual run. Admins can press **Run now** on `/backups`.
- The object and `.manifest.json` contain only encrypted records, identities, metadata and a SHA-256; **the keyset is never uploaded**. The manifest carries a key fingerprint so restore can reject the wrong key.
- Grant `PutObject`, `GetObject` and `ListBucket` on the prefix. Add `DeleteObject` only when application retention is enabled.
- Retention is opt-in. Both limits default to `0` (unbounded); `min_snapshots` defaults to `2` and is a hard floor. When enabled, the leader prunes complete snapshot/manifest pairs under the current cluster prefix after a successful upload. Other prefixes, cluster IDs, orphan objects and key-escrow objects are untouched. A failed delete does not fail the backup; the run status carries `retention_error`.
- Recommended production values are `maxSnapshots=30`, `maxAge=2160h`, `minSnapshots=2`. Bucket lifecycle remains a valid alternative when the backend has no `DeleteObject` permission.
- SSE-S3 `AES256` is the default; `aws:kms` uses the configured KMS key. `none` is for local MinIO only.
- The local compose profile `backup` runs `pgsty/minio` and initializes `ans-backups`; test credentials live only in that file.

Restore is offline and refuses a bad checksum, schema or key:

```bash
ANS_BACKUP_S3_ACCESS_KEY=... ANS_BACKUP_S3_SECRET_KEY=... \
ans-backend restore \
  --from s3://ans-backups/ans-backups/<cluster>/<date>/<object>.snapshot.json.gz \
  --data-dir /srv/restore/data \
  --key-file /srv/restore/master.key \
  --s3-endpoint minio.example:9000 \
  --s3-secure
```

- Without `--raft`, the command writes a single-node bbolt `store.db`.
- With `--raft`, it writes an FSM `store.db` only. A logical snapshot does not contain `raft.db`, the Raft term or cluster membership.

### Full-cluster restore (three nodes, one snapshot)

The chart can seed every fresh pod from the same logical snapshot before Raft bootstraps. This is the supported three-node recovery path; it never overwrites an existing `store.db`.

1. Stop the old cluster: `kubectl -n argocd scale statefulset ans-anchor-safe --replicas=0`. Restoring while old nodes are running risks split brain.
2. Give the new pods fresh data directories (new PVCs or a new release). Do not reuse a PVC that still contains `store.db`.
3. Install with restore enabled and the same bucket and credentials used for backups:

```bash
helm upgrade --install ans deploy/helm -n argocd \
  --set restore.enabled=true \
  --set restore.objectKey='<cluster>/<date>/<object>.snapshot.json.gz' \
  --set backup.s3.endpoint=minio.example:9000 \
  --set backup.s3.bucket=ans-backups \
  --set backup.s3.existingSecret=ans-backup-s3 \
  --set backup.s3.region=us-east-1
```

4. Each pod runs `ans-backend restore --raft` in an init container when `/data/store.db` is absent, using the shared key Secret and `backup.s3` credentials. All three pods must import the same object; a partially seeded set leaves inconsistent FSMs.
5. The lowest voter ID bootstraps the new Raft cluster once all peers are reachable; the other pods join through the headless service. No per-pod bootstrap flag is needed.
6. Verify:

```bash
ans --backend https://ans.example --token "$ANS_TOKEN" cluster status
# cluster: <logical cluster id>  store: <store id>  leader: ans-anchor-safe-0
# three voters, one leader
ans --backend https://ans.example --token "$ANS_TOKEN" get <project>/<env>/<secret>#<field>
```

7. Disable restore again (`--set restore.enabled=false`) so a later accidental fresh PVC does not silently re-seed stale data.

The logical `store_id` and `cluster_id` from the FSM are preserved; `raft.db`, the Raft term and the member list are new. `/v1/cluster` shows the restored logical IDs and the new members. If a pod still has the old `raft.db`, it tries to rejoin the old cluster — wipe that data directory instead.

### Replace one lost node

Membership changes are admin-only, leader-forwarded, one at a time and audited. Check `ans cluster status` first.

```bash
# A pod with an intact PVC rejoins by itself; no membership change is needed.
# For a dead node or a lost PVC, remove it only after confirming it is gone:
ans --backend ... --token ... cluster remove-voter --id ans-anchor-safe-2 --dead

# Start the replacement with the same StatefulSet ID and an empty PVC, then:
ans --backend ... --token ... cluster add-voter \
  --id ans-anchor-safe-2 \
  --address ans-anchor-safe-2.ans-anchor-safe-headless.argocd.svc:8300 \
  --api-url http://ans-anchor-safe-2.ans-anchor-safe-headless.argocd.svc:8080
```

- `--api-url` is optional. Its host must match the `--address` host; the admin token is only sent to that peer. With `--api-url` the command waits for catch-up; without it, it reports `catching up` and you poll `cluster status`.
- Removing the current leader is refused: `cluster transfer-leader --id <other>` first.
- The API refuses the last voter, any change that leaves fewer than two voters, duplicate IDs or addresses, and a fourth voter.
- No leader or no quorum means `503 not_ready`; nothing is changed.

### Key escrow

The keyset must be recoverable without living next to the data backup. The backend uploads an age-encrypted copy to a **separate bucket with separate credentials**; the age private identity is never loaded by the running server.

```bash
# Generate once; keep the identity offline/KMS-escrowed, publish only the recipient.
age-keygen -o /tmp/ans-age.key
age-keygen -y /tmp/ans-age.key

ANS_KEY_ESCROW_ENABLED=true
ANS_KEY_ESCROW_AGE_RECIPIENT=age1...
ANS_KEY_ESCROW_S3_ENDPOINT=minio.example:9000
ANS_KEY_ESCROW_S3_BUCKET=ans-key-escrow
ANS_KEY_ESCROW_S3_PREFIX=escrow
ANS_KEY_ESCROW_S3_REGION=us-east-1
ANS_KEY_ESCROW_S3_PATH_STYLE=true
ANS_KEY_ESCROW_S3_SECURE=true
ANS_KEY_ESCROW_S3_SSE=AES256
ANS_KEY_ESCROW_S3_ACCESS_KEY=...
ANS_KEY_ESCROW_S3_SECRET_KEY=...
```

- The leader runs escrow after the store identity is ready; admins can press **Escrow now** on `/backups`.
- The status shows the public recipient, last result and keyset fingerprint; it never shows the private identity.
- A changed keyset is re-escrowed; v1 overwrites the stable `<store-id>/master.key.age` object with the current keyset, including old keys until retirement. See [Key rotation](#key-rotation).
- Identity loss makes escrow useless. Store it in a different system from the escrow bucket (password manager, KMS-escrowed secret, offline media).
- Restore unlocks explicitly:

```bash
ans-backend restore \
  --from s3://ans-backups/.../object.snapshot.json.gz \
  --data-dir /srv/restore/data \
  --key-escrow \
  --age-identity-file /secure/ans-age.key \
  --key-out /srv/restore/master.key \
  --escrow-s3-endpoint minio.example:9000 \
  --escrow-s3-bucket ans-key-escrow \
  --escrow-s3-prefix escrow \
  --s3-endpoint minio.example:9000
```

The unwrapped key is written with `0600` and must match the data manifest's `key_sha256`; a wrong identity, tampered object or existing `--key-out` is refused. Use `--raft` for a fresh single-node FSM restore, as above.

## Restore drill (required)

Run this before every upgrade and at least quarterly. The automated version is `go test -race ./test/restore`.

```bash
R=/srv/ans-restore
mkdir -p "$R"
tar -xzf ans-data-YYYY-MM-DD.tgz -C "$R"
tar -xzf ans-key-YYYY-MM-DD.tgz -C "$R"

./bin/ans-backend \
  --listen 127.0.0.1:18080 \
  --data-dir "$R/data" \
  --key-file "$R/devkeys/master.key" \
  --token "$ANS_TOKEN"

./bin/ans --backend http://127.0.0.1:18080 --token "$ANS_TOKEN" get <project>/<env>/<secret>#<field>
```

Pass criteria:

1. The value is readable and byte-identical to what you expect.
2. `grep -r '<known-value>' "$R/data"` returns nothing.
3. `/readyz` returns `ready`.

Record the date, the backup names and the operator in the change log. A restore that was never rehearsed is not a backup.

Negative drill: restore `data/` **without** the key and confirm reads fail with `key_mismatch` and no value is returned.

## Key rotation

Rotation is additive: a new AES-256-GCM key becomes primary, old keys stay in the keyset for decryption. Existing records keep their old key until the re-encrypt job rewrites them. Do not retire an old key before re-encryption and backup-inventory checks finish.

1. Take a fresh backup and verify it restores.
2. Stop writes to the release and rotate a copy of the keyset:

   ```bash
   kubectl -n argocd get secret ans-anchor-safe-key \
     -o jsonpath='{.data.master\.key}' | base64 -d > /tmp/master.key
   ans-backend key rotate --key-file /tmp/master.key --out /tmp/master.key.new
   ans-backend key info --key-file /tmp/master.key.new
   ```

3. Replace the key Secret and restart every backend node with the same keyset:

   ```bash
   kubectl -n argocd create secret generic ans-anchor-safe-key \
     --from-file=master.key=/tmp/master.key.new \
     --dry-run=client -o yaml | kubectl apply -f -
   kubectl -n argocd rollout restart statefulset/ans-anchor-safe
   kubectl -n argocd rollout status statefulset/ans-anchor-safe
   ```

4. Confirm every node reports the same key IDs, then start re-encryption as an admin:

   ```bash
   curl -fsS -X POST -H "Authorization: Bearer $TOKEN" \
     "$ANS_BACKEND/v1/keys/reencrypt"
   curl -fsS -H "Authorization: Bearer $TOKEN" "$ANS_BACKEND/v1/keys/status"
   ```

   Value routes return `503` while `maintenance` is true. The job rewrites every project index and secret under the new primary. If it fails, old keys are still present; fix the cause and retry. Do not retire anything.

5. Take and verify a new backup. Old backups remain restorable while every key ID in their manifest is still present in the keyset.

6. Retire an old key only after re-encryption and after all backups using it have expired. Run against a stopped store and the backup inventory:

   ```bash
   ANS_BACKUP_S3_ACCESS_KEY=... ANS_BACKUP_S3_SECRET_KEY=... \
   ans-backend key retire --key-file /tmp/master.key.new --key-id <old-id> \
     --data-dir /srv/ans/data \
     --s3-endpoint minio.example:9000 --s3-bucket ans-backups --s3-prefix ans-backups
   ```

   The command scans live FSM records and backup manifests. It refuses if the key is still used. If the backup inventory is unavailable or a legacy manifest has no `key_ids`, it refuses unless `--force` is explicitly supplied after manual review. Run it only against a stopped store; in a three-node cluster, confirm the Raft logs have been compacted/snapshotted after re-encryption before retiring a key that old log entries may still reference.

7. Back up the new keyset and escrow it separately. A changed keyset is re-escrowed with all keys it contains.

The backend cannot write a Kubernetes Secret; the Secret update and node restart are operator steps. Keep the pre-rotation keyset until re-encryption and restore verification are complete.

## Key management

- The keyset must be mode `0600`; the backend refuses looser permissions.
- **Losing the key loses every stored value.** There is no recovery path and no backdoor.
- Use additive rotation and re-encryption before retiring an old key; see [Key rotation](#key-rotation). Never delete a key still used by live records or backups.
- Keep the key out of Git, out of CI logs and out of the same backup destination as the data.

### Anchorage custody

`ans-backend anchorage` is the optional custody service that keeps the keyset
encrypted at rest instead of putting `master.key` in a Secret. It starts
`moored`, serves the keyset only after an operator casts off, and exports an
age-encrypted `lifeboat` for recovery. Full API, states and threat model:
[anchorage.md](anchorage.md).

- A restart of one replica can `take a tow` from a live peer; a full cold start
  needs the passphrase or a lifeboat, by design.
- Keep key escrow enabled. The lifeboat is a second offline copy, not a
  replacement for escrow.
- `anchorage.backup.enabled=true` uploads the encrypted envelope to S3 on
  init/rotation/startup (`latest.json` + timestamped copies). Restore it with
  `ans-backend anchorage restore-envelope` or by recreating the envelope Secret;
  the passphrase is still required.
- Helm: set `anchorage.enabled=true`, then run one
  `ans anchorage cast-off --init` command from the pod. The backend fetches the
  keyset and starts without a keyset Secret.
- With `restore.enabled`, a `fetch-key` init container downloads the keyset
  before `restore-data`. Restore Anchorage first (envelope Secret or lifeboat),
  cast it off, then let the backend restore run.
- Kubernetes Secret storage, per-workload TokenReview identity and mTLS are not
  part of this release; the in-cluster path uses a token Secret.

## Upgrades

1. Run the restore drill against the current backup.
2. Stop the backend.
3. Back up `data/` and `devkeys/`. This release uses storage schema 4 (project index with environments, one record per secret) and has no migration path; start with a fresh data directory and recreate projects, environments and secrets. For the single-node Compose dev environment, `make dev-reset` moves the old store to `data.bak.<timestamp>` and keeps `devkeys/`.
4. Update manifests to `ans:<project>/<env>/<secret>#<field>`; old references fail the render.
5. Replace the binary, start it, check `/readyz`, and read one secret.

A downgrade is not supported. Keep the previous binary until the new one has served reads successfully.

## Argo CD plugin

The plugin runs as an `argocd-repo-server` sidecar and resolves references at render time. Full guide: `docs/argo.md`.

- Install the chart into the Argo CD namespace with `argocd.enabled=true` so the sidecar can read the token Secret.
- The sidecar is applied with a patch, not owned by Helm. **Re-apply it after every Argo CD upgrade**:

```bash
kubectl -n argocd get configmap ans-anchor-safe-repo-server-patch \
  -o jsonpath='{.data.patch\.yaml}' \
  | kubectl -n argocd patch deployment argocd-repo-server --patch-file /dev/stdin
```

- Verify the sidecar: `kubectl -n argocd get deploy argocd-repo-server -o jsonpath='{range .spec.template.spec.containers[*]}{.name}{"\n"}{end}' | grep -x ans-plugin`.
- After an ans chart upgrade that changes the CMP config, restart the repo-server so the sidecar reloads it.
- Failures are fail-closed: the sync message names the code (`reference_not_found`, `unauthenticated`, `backend_unavailable`, ...). See the table in `docs/argo.md`.
- The plugin holds no key and never logs values. In Helm mode it resolves values before Helm; one values file uses stdin, several use short-lived `0600` files that are removed on success and failure. To confirm no leak: `kubectl -n argocd logs deploy/argocd-repo-server -c ans-plugin | grep -F '<known-value>'` must return nothing.
- Remote Helm charts need a writable Helm home (the chart mounts an emptyDir at `argocd.helmHome`) and a private repository Secret. Set `argocd.helmCredentials.secretName` and the matching file names; the plugin reads them read-only and passes `--username`/`--password` to Helm.
- For a passwork migration, keep the existing Helm repository Secret and `HELM_*` plugin parameters, switch `plugin.name` to `ans`, and replace `<pap:...>` with `<ans:...>`. Remove the passwork sidecar only after the apps render correctly.
- The plugin runs only when the Application sets `plugin.name: ans`; a source without it renders natively.

### Automatic Argo refresh, sync and refresh

Secret changes hard-refresh the applications that registered the changed field to force a fresh render/cache refresh, sync them, wait for the sync operation to finish, then hard-refresh again.

- Enable with `argocd.refresh.enabled=true` and a token Secret; the token needs `applications, get` and `applications, sync` (unless `argocd.refresh.sync=false` keeps refresh-only behavior). Create it with [docs/argo.md](argo.md#create-the-refresh-token).
- Hard refresh first is required because Argo CD caches manifests by Git revision while ans values are external; without it sync can apply a cached old manifest and leave the Secret unchanged.
- Sync uses ordinary apply semantics without prune/force/replace so existing Secrets update in place; wait up to `syncTimeout` (default 5m). `409` and `400 another operation is already in progress` wait for the running operation and retry sync once before the final refresh.
- Registration is automatic from `ans generate`; the Application must set `plugin.name: ans`.
- Check `argo_refresh` and `argo_sync` audit events: `curl /v1/audit?op=argo_refresh` / `op=argo_sync` with an admin/view token.
- A 10s per-app debounce limits rotation storms; tune `debounce` and `concurrency` if Argo load is high.
- The index is backed up with the store. After an upgrade/old-backup restore it may be empty; hard-refresh the ans apps once or let their next render populate it.
- Refresh/sync failure is fail-open for the secret write; inspect audit `decision=error` and retry. A deleted application is removed on 404.
- On restart, indexed apps are refreshed in a staggered pass without syncing, so a backend restart does not trigger a mass sync.
- One Argo instance is supported in this release; disabling the feature requires no data migration.

## Access control

Identity and role management are documented in `docs/auth.md`.

- The root token is the break-glass admin. It comes from the chart Secret
  (`ans-anchor-safe-token` for a release named `ans`) and cannot be revoked
  through the API. Read it with
  `kubectl -n argocd get secret ans-anchor-safe-token -o jsonpath='{.data.token}' | base64 -d`.
- There is no username/password login. The UI asks for a token: with the default
  ClusterIP Service run
  `kubectl -n argocd port-forward svc/ans-anchor-safe 18080:80`, open
  `http://127.0.0.1:18080/ans/` (with `basePath: /ans`) and paste it. See
  `docs/auth.md#bootstrap-access`.
- Create one scoped token per person, for a project, an environment or a single secret:
  `ans --token "$ROOT" token create --name alice --project payments:viewer --expires-in 720h`,
  `ans --token "$ROOT" token create --name bob --env payments/dev:viewer`,
  or `ans --token "$ROOT" token create --name carol --secret payments/dev/database:viewer`.
- New tokens default to 90 days. Use `--no-expiry` only for a service account that cannot rotate; `expires_in: 0` has the same meaning through the API.
- The token is printed once; hand it over and never store it in Git or a ticket.
- `ans token list` shows the expiry and `valid`/`expired` state. An expired token returns `401`; extend it with an identity update or issue a new one.
- Rotate a leaked token with `ans token rotate <id>`: the old token stops working immediately and the new token is printed once.
- Revoke with `ans token revoke <id>`; it takes effect immediately on every node.
- The Argo plugin gets a `viewer` service token for the projects, environments or secrets it renders, never an admin token. Grant it `--can-register-apps` (and viewer bindings) so `ans generate` can populate the refresh index; editor/viewer bindings alone are not enough.
- Rotate the root by changing the Secret value and restarting the StatefulSet; scoped identities are unaffected.
- Upgrade order: this release changes the schema and grammar; back up, recreate the store, update manifests, then create identities.
- Lockout check: if every scoped admin is revoked, the root token still works.

### Entity slugs and metadata

- Project, environment and secret keys are immutable slugs; URLs, CLI and `<ans:project/env/secret#field>` references keep using them. Display names (`display_name`), descriptions, owners, tags and actor/timestamp metadata are additive fields in the encrypted project index; old records fall back to `display_name=slug` without migration.
- Create requests still accept legacy `{"name":"<slug>"}`; new requests use `{"slug":"<slug>","display_name":"<name>",...}`. Duplicate slugs return 409 `conflict` with `error.details.suggested_slug`.
- Metadata updates use `PATCH /v1/projects/{p}`, `PATCH /v1/projects/{p}/envs/{e}` or `PATCH /v1/projects/{p}/envs/{e}/secrets/{s}` with any subset of `display_name`, `description`, `owner`, `tags`; audit ops are `project_metadata`, `env_metadata` and `secret_metadata`. Secret field writes and copy preserve metadata.

### Usage references, checks and server-side copy

- `POST /v1/usages` and `ans usage register --kind <argocd|ansible|gitlab|other> --name <name> [--namespace ns --project p --repo repo --path path --revision rev --owner team] <ref>...` record where and by whom a secret is used; `--clear` removes the record. The token needs the registration capability (`ans token create --can-register-apps`) and view access to every referenced secret; `registered_by` is filled from the token. Legacy `POST /v1/applications/refs` remains compatible and appears as kind `argocd`.
- `GET /v1/projects/{p}/envs/{e}/secrets/{s}/refs` returns usages filtered to that secret with kind, namespace/name, source repo/path/revision, owner, registered_by, updated_at and fields; it never returns values. The UI **Used by** panel renders this.
- `POST /v1/check` and `ans check [refs...]` (or `ans check` with YAML on stdin) validate references without returning values: 200/exit 0 on success, 403/exit 1 forbidden, 404/exit 4 missing, 400/exit 2 invalid. Audit op `check` is emitted.
- `POST /v1/projects/{p}/envs/{e}/secrets/{s}/copy` accepts `{target_env, target_secret, overwrite}` and atomically copies all fields within the same project (source view + target edit required); `overwrite` defaults false and a conflict returns 409 `secret_exists`. The UI **Copy to…** dialog wraps it. Audit op `secret_copy` records target scope and source fields; the target refresh event is enqueued.

## Raft cluster

The three-node chart runs one Raft group; see `docs/raft.md` for architecture and bootstrap.

- Health: `kubectl -n argocd get statefulset ans-anchor-safe`; `curl /v1/cluster` shows the leader, term and members.
- Failover is automatic: a killed leader is replaced within the election timeout. Requests during the window return `503 not_ready`; retry them.
- Quorum: two healthy nodes are enough. With fewer, the API fails closed. Do not "fix" this by restarting pods until the surviving nodes agree.
- Node with a lost PVC: restore the volume from the node's backup, then delete the pod so it restarts on the restored volume. It rejoins and catches up. If no volume snapshot exists, replace the voter with `ans cluster remove-voter`/`add-voter` (see above).
- Key: all nodes mount the same `ans-anchor-safe-key` Secret. Back it up separately; losing it loses the data.
- Peer TLS: the certificate lives in `ans-anchor-safe-peer-tls`. To rotate, delete the Secret, run `helm upgrade`, then roll the StatefulSet (`kubectl rollout restart statefulset/ans-anchor-safe`).
- Upgrades roll one pod at a time; watch `/v1/cluster` and the application health between steps.

### Local three-node environment

For a local cluster without Kubernetes, use the dedicated Compose file. It is test-only: plaintext peer traffic, the shared `devkeys/master.key`, and no backups or escrow.

```bash
make dev-raft3     # start attached on 8080/8081/8082
make raft3-smoke   # start, write/read, fail over the leader, rejoin, stop
make raft3-down    # stop and remove the containers
```

- Data: `data/raft3/node0..2`; delete that directory for a clean cluster (`RESET=1 make raft3-smoke` does it for you).
- Token: `dev-token-0123456789`; all nodes use the same key.
- No node has a bootstrap role: all peers are listed, and the lowest voter ID creates the cluster once every peer answers; `--raft-bootstrap` is recovery-only.
- Host ports are configurable with `ANS_RAFT3_API_0/1/2` and `ANS_RAFT3_RAFT_0/1/2`, so the cluster can run beside the single-node `make dev` stack.
- Inspect: `ans --backend http://127.0.0.1:8080 --token dev-token-0123456789 cluster status`.
- Stopping a container does **not** remove its voter; the configuration still lists three voters and the remaining two keep quorum. Use `cluster remove-voter --dead` only when you are permanently replacing that node.

### Node restore drill

1. Note the volume: `kubectl -n argocd get pvc | grep data-ans-anchor-safe`.
2. Back up the volume with a CSI `VolumeSnapshot` (or a helper pod that tars the directory) and back up the key Secret separately.
3. Stop the node: `kubectl -n argocd delete pod ans-anchor-safe-<n>`.
4. Delete the PVC `data-ans-anchor-safe-<n>` and recreate it from the snapshot or a copy.
5. The StatefulSet recreates the pod; it mounts the restored volume and rejoins.
6. Verify `kubectl -n argocd get pods`, `/v1/cluster`, and read one value.

The automated version is `go test -race ./test/raft/`.

## Incident playbook

| Symptom | Likely cause | Action |
|---|---|---|
| start fails with `store ... is locked by another process` | two backends on one data directory | stop the extra process; never run two writers |
| `readyz` = `key_missing` | key path wrong, file unreadable, permissions too open | fix path/permissions; restore the key backup |
| `readyz` = `key_mismatch` | wrong key loaded, or data restored from another installation | restore the matching key; do not delete data |
| every call returns `401` | token mismatch | compare `--token` / `ANS_TOKEN` with the backend value |
| `413 payload_too_large` | value > 64 KiB, document > 1 MiB, body > 1 MiB | split the project or shorten the value |
| `400 invalid_argument` | invalid name, binding scope or empty value | project `^[a-z0-9][a-z0-9.-]{0,62}$`; secret/field `^[a-z0-9][a-z0-9._-]{0,127}$` |
| `404 not_found` | missing project, environment, secret or field | `ans projects`, `ans secrets <project>/<env>`, `ans fields <project>/<env>/<secret>` |
| `422 schema_unsupported` | a pre-schema-4 document is present | back up, start with a fresh data directory, recreate data |
| `500 corrupt` | record failed consistency checks | restore from backup; do not edit the data file |
| `500 key_mismatch` | ciphertext cannot be authenticated | restore the matching key; check for tampering |

## Audit

- One JSON event per operation on **stdout**; the same value-free event is appended to the replicated audit log.
- Fields: `ts`, `request_id`, `op`, `caller`, `project`, `env`, `secret`, `source_project`/`source_env`/`source_secret` (for copy), `field`/`fields`, `decision`, `revision`, `ciphertext_sha256`, `duration_ms`. Usage/check/copy events use `usage_register`, `check` and `secret_copy`.
- Values are never logged. `ciphertext_sha256` is a digest of the ciphertext, not of the secret.
- Admins read the retained log at `GET /v1/audit` or the **Audit** page: newest-first, filters, cursor pagination, retention metadata. Reads are leader-served and leader-forwarded.
- Retention is bounded by `ANS_AUDIT_MAX_EVENTS` (default 10000) and `ANS_AUDIT_MAX_AGE` (default 2160h/90d). Count is enforced on append; the leader prunes age hourly. Oldest events are evicted first.
- A successful allow operation fails closed with `503 not_ready` if its audit append cannot commit. A denied operation still returns its denial. A mutation may have applied before the 503: reconcile with a read/revision retry before retrying blindly.
- Identity create/rotate are atomic: the identity and its `identity_create`/`identity_rotate` event commit together. If the audit append fails, no identity/token is created; a failed rotation leaves the old token valid.
- Denied-operation audit is best-effort and bounded to 16 concurrent appends. Excess denied events are dropped with a log line; the `401`/`403` response is unchanged and is never delayed by the audit log.
- Follower-local `auth_expired` and other pre-forward denials remain on stdout; the replicated view covers leader-served operations. Keep shipping stdout to your SIEM (Loki, Vector, Filebeat) and correlate through `request_id`.
- Snapshots and logical backups include retained audit records. Old backups without audit restore with an empty log; backup size follows retention.
- Run the local drill with `make audit-drill`; it writes, filters, paginates, restarts and re-reads the log.


## Capacity and limits

| Limit | Value |
|---|---|
| value size | 64 KiB |
| index or secret record | 1 MiB |
| request body | 1 MiB |
| references per resolve | 256 |
| writers per data directory | 1 |

Every field write re-encrypts one secret record plus the project index; other secrets are untouched. The index grows with secret/field names, not values; split a project if the index approaches 1 MiB.

## Security posture

- Scoped identities carry `viewer`/`editor` roles on a project, an environment or a single secret; the root token is the break-glass admin. Deny by default, and every value operation is authorized server-side.
- Only the backend holds the key. It never creates plaintext Kubernetes `Secret` objects.
- The API speaks plain HTTP. Put it behind TLS termination and keep it on a private network; do not expose it to the internet.
- The data file contains ciphertext; a copy without the key is useless.
- Treat the backend namespace as sensitive: no shared `exec`, no broad `get secrets`, no debug sidecars.

## Pre-deployment checklist

- [ ] restore drill passed today, with the backup you intend to rely on
- [ ] key backup stored separately and readable by the on-call operator
- [ ] token is random, at least 16 bytes, and stored in your secret manager
- [ ] audit stdout shipped to a durable sink
- [ ] TLS termination and network policy in place
- [ ] one backend instance per data directory

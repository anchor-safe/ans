# Anchorage keyset custody

Anchorage is the small service that keeps the master Tink keyset encrypted at
rest and serves it only while an operator has cast off. It is not a value API,
a secret store or a Vault replacement: it has one job and no store of its own.

## States

| State | Meaning |
|---|---|
| `moored` | no keyset in memory; `/readyz` returns `503 anchorage_moored`; `/v1/anchorage/keyset` is refused |
| `underway` | keyset loaded; trusted callers can fetch it and readiness is `ready` |

Actions use the same language:

- **cast off** — decrypt the envelope with the passphrase and go `underway`.
- **moor** — wipe the keyset and KEK from memory and go `moored`.
- **take in tow** — a `moored` replica asks a live peer for keyset + KEK.
- **lifeboat** — an age-encrypted offline copy of the keyset.

## At rest

The blob is a JSON envelope (`ans-anchorage-1`) with the Argon2id parameters,
salt, nonce and ciphertext. The production cost is Argon2id with 64 MiB,
3 iterations and 4 threads; AES-256-GCM protects the keyset. The file store
writes a 0600 file atomically inside a 0700 directory. The keyset itself is
never written in plaintext and never appears in status, logs or errors.

```json
{
  "format": "ans-anchorage-1",
  "version": 1,
  "kdf": {"algorithm": "argon2id", "time": 3, "memory": 65536, "threads": 4},
  "salt": "...",
  "nonce": "...",
  "ciphertext": "...",
  "updated_at": "..."
}
```

## Run it

```bash
# first start: create the keyset, then stay underway
ans-backend anchorage \
  --listen=:8090 \
  --data-dir=/var/lib/ans-anchorage \
  --token-file=/run/secrets/anchorage-token \
  --init \
  --passphrase-file=/run/secrets/anchorage-passphrase

# operator CLI (point --backend at the Anchorage service)
ans --backend http://127.0.0.1:8090 --token "$ANS_ANCHORAGE_TOKEN" anchorage status
ans --backend http://127.0.0.1:8090 --token "$ANS_ANCHORAGE_TOKEN" anchorage moor
ans --backend http://127.0.0.1:8090 --token "$ANS_ANCHORAGE_TOKEN" anchorage cast-off --passphrase-file=./passphrase
ans --backend http://127.0.0.1:8090 --token "$ANS_ANCHORAGE_TOKEN" anchorage lifeboat --recipient age1... --out recovery.age
ans --backend http://127.0.0.1:8090 --token "$ANS_ANCHORAGE_TOKEN" anchorage recover --lifeboat recovery.age --identity age.key --passphrase-file=./new-passphrase
```

Without `--passphrase-file` or `--init`, the service starts `moored`. If
`--peers` is set, it keeps trying to take a tow every two seconds. `--init` is
idempotent: it creates the keyset only when the store is empty, so a container
restart with the same command still casts off.

TLS is optional on the listener: `--tls-cert`, `--tls-key` and `--tls-ca`; with
a CA the listener requires a client certificate. Peer calls trust the same CA
and reuse the listener certificate as the client certificate.

## Kubernetes and Helm

`anchorage.enabled=true` deploys Anchorage next to the backend. The backend
StatefulSet stops mounting the keyset Secret, skips the drop-anchor Job and the
copy-key init container, and starts with `--key-source=anchorage`. The envelope
lives in a Kubernetes Secret; `/keys` is a memory-backed `emptyDir`, so the
fetched keyset never touches the data PVC.

```yaml
anchorage:
  enabled: true
  replicas: 2
  port: 8090
  secretName: ""        # defaults to <fullname>-anchorage-keyset
  tokenSecretName: ""   # defaults to <fullname>-anchorage-token
```

First install:

```bash
helm upgrade --install ans oci://... --set anchorage.enabled=true

POD=$(kubectl -n argocd get pod -l app.kubernetes.io/component=anchorage \
  -o jsonpath='{.items[0].metadata.name}')
printf '%s\n' "$PASSPHRASE" | kubectl -n argocd exec -i "$POD" -- \
  ans --backend http://127.0.0.1:8090 \
  --token-file /run/secrets/anchorage-token \
  anchorage cast-off --init
```

A full step-by-step Kubernetes tour is in [quickstart.md](quickstart.md).

`cast-off` reads the passphrase from stdin; mount a file and use
`--passphrase-file` if you prefer. The backend retries until Anchorage serves
the keyset; a fresh install therefore waits for this one command. There is no
auto-unseal.

The Anchorage ServiceAccount may create Secrets in the namespace and may
get/update only the envelope Secret. `networkPolicy.enabled=true` restricts
ingress to backend pods. This package uses a token Secret, not mTLS.

`restore.enabled` works with Anchorage: a `fetch-key` init container downloads
the keyset from Anchorage into the memory-backed `/keys` before `restore-data`
runs. Anchorage must be `underway`; cast it off first. For a full-cluster
restore, make Anchorage serve first: recreate its envelope Secret from the etcd
backup or import a lifeboat with `ans anchorage recover`, cast off, then let the
backend `fetch-key` run and import the snapshot. The envelope Secret is not
owned by Helm, so `helm uninstall` leaves it behind; delete it manually only
when you intend to lose the keyset.

## Rotation with Anchorage

```bash
ans --backend ... --token ... anchorage keyset --out keyset.bin
ans-backend key rotate --key-file keyset.bin
ans --backend ... --token ... anchorage replace --in keyset.bin
kubectl -n argocd rollout restart statefulset/ans-anchor-safe
```

`replace` re-encrypts under the same passphrase and bumps the version. The
backend fetches the keyset at startup, so restart the pods to load the new
primary key. `ans-backend key retire` still runs offline on the exported file.

## Kind end-to-end

`test/e2e-kind/anchorage/run.sh` is the full path on a disposable kind cluster:

```bash
make test-e2e-kind-anchorage   # or: test/e2e-kind/anchorage/run.sh
KEEP=1 test/e2e-kind/anchorage/run.sh   # keep the cluster for inspection
```

It creates kind, installs a default local-path StorageClass, builds and loads
the backend image, installs the chart with `anchorage.enabled=true`, casts off
one replica, waits for the second to take a tow, reads a value through the
backend, rotates the keyset, checks the rotated primary key after a backend
restart, restarts an Anchorage replica and a backend pod, and reads again.

CI runs the same script from `.github/workflows/kind-e2e.yml` for changes to
`cmd/ans-backend`, `internal/anchorage`, `deploy/backend`, `deploy/helm` or the
script itself.

## Envelope backup

The encrypted envelope can be copied to an S3-compatible bucket. Nothing
plaintext is uploaded; the passphrase and age identity stay offline.

```yaml
anchorage:
  backup:
    enabled: true
    s3:
      endpoint: minio.example:9000
      bucket: ans-anchorage
      prefix: ans-anchorage
      existingSecret: ans-backup-s3
```

`existingSecret` must contain `access-key` and `secret-key` (keys are
configurable). Uploads happen on init, rotation/import and startup:
`<prefix>/latest.json` is the restore target, plus a timestamped copy for
history. `/v1/anchorage/status` reports the last upload and error;
`/v1/anchorage/backups` lists object keys, sizes and modification times under
the prefix without reading their encrypted contents. A failed upload never
rolls back the local envelope. In the chart, `ans-backend` proxies the
admin-only `/v1/anchorage/status` and `/v1/anchorage/backups` routes so the UI
Backups page can show the envelope backup status and recent objects next to
data snapshots and key escrow.

Restore a file store:

```bash
# download <prefix>/latest.json from S3 first
ans-backend anchorage restore-envelope \
  --from latest.json --data-dir /var/lib/ans-anchorage
# start Anchorage, then cast off
```

Restore a Kubernetes Secret:

```bash
kubectl -n ans create secret generic ans-anchor-safe-anchorage-keyset \
  --from-file=keyset=latest.json --dry-run=client -o yaml | kubectl apply -f -
kubectl -n ans rollout restart statefulset/ans-anchor-safe-anchorage
# cast off one replica; the second takes a tow
```

The envelope copy is an extra artifact, not a replacement for key escrow. If
the passphrase is lost, the envelope is useless; if the envelope is lost, the
lifeboat/escrow keyset still recovers the data. Full DR order: restore the
envelope (or import a lifeboat), cast off, let the backend `fetch-key`, then
restore the data snapshot.

## API

Every `/v1` call requires `Authorization: Bearer <token>`. `/healthz` and
`/readyz` stay open.

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | process alive |
| GET | `/readyz` | `ready` or `503 anchorage_moored` |
| GET | `/v1/anchorage/status` | state, version, primary key, key IDs, peers, last backup upload/error |
| GET | `/v1/anchorage/backups` | envelope backup object metadata (`key`, `size`, `last_modified`); `503 backup_disabled` without a sink |
| POST | `/v1/anchorage/cast-off` | `{"passphrase":"..."}`; wrong passphrase waits 750 ms and returns `400 invalid_passphrase` |
| POST | `/v1/anchorage/moor` | drop the keyset from memory |
| GET | `/v1/anchorage/keyset` | `application/octet-stream` keyset; `409 anchorage_moored` when moored |
| PUT | `/v1/anchorage/keyset` | replace the keyset (rotation) and bump the version |
| GET | `/v1/anchorage/lifeboat?recipient=age1...` | age-encrypted recovery copy |
| POST | `/v1/anchorage/import` | `{"passphrase":"...","keyset":"<base64>"}`; seals a recovered keyset and goes underway |
| POST | `/v1/anchorage/tow` | peer-only: keyset, KEK, KDF parameters and version |

The tow response contains key material by design; the token is the trust
boundary. In Kubernetes, put it behind mTLS and a per-workload identity.

## Threat model

What this protects against:

- `get secret` and etcd snapshot readers: the envelope is ciphertext.
- accidental plaintext copies in the data directory or PVC; in Kubernetes the
  fetched keyset is written only to a memory-backed volume.
- untracked access: every keyset read and state change is logged with the
  remote address and operation.

What it does not protect against:

- cluster-admin, root on a node, or a memory dump of an `underway` replica.
- `exec` into a pod that already holds the keyset.
- a stolen Anchorage token: rotate it like any other credential.
- a full cold start without a human: by design there is no auto-unseal. Restart
  one replica and it takes a tow; restart all of them and an operator casts off
  with the passphrase.

The lifeboat is an additional offline copy, not a replacement for key escrow.
Keep escrow enabled and store the age identity away from the cluster.

## Limits and next step

This package ships the service, file and Kubernetes Secret stores, token auth,
peer tow, the operator CLI and the Helm integration. Still deferred:

- per-workload TokenReview identity and mTLS between ans and Anchorage;
- automatic rotation and re-encryption orchestration;
- cloud KMS/TPM unseal.

Unattended unseal is deliberately absent: a passphrase in the cluster would
return the keyset to a Secret and defeat the point.

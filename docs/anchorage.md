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

## API

Every `/v1` call requires `Authorization: Bearer <token>`. `/healthz` and
`/readyz` stay open.

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | process alive |
| GET | `/readyz` | `ready` or `503 anchorage_moored` |
| GET | `/v1/anchorage/status` | state, version, primary key, key IDs, peers |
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
- accidental plaintext copies in the data directory.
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

This package ships the service, file store, token auth, peer tow and the
operator CLI. The Kubernetes Secret store, TokenReview identity, Helm wiring,
`ans-backend --key-source=anchorage`, Compose profile and the end-to-end drill
land in the integration package. Until then the ans value API still reads
`--key-file`.

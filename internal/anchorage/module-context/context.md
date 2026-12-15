# internal/anchorage — keyset custody service

## Purpose

Keep the master Tink keyset encrypted at rest and serve it only while an
operator has cast off. One job: custody, not secret storage.

## Responsibilities

- Owns: the `ans-anchorage-1` envelope (Argon2id + AES-256-GCM), the
  `moored`/`underway` state machine, the file and Kubernetes Secret stores, the
  HTTP API, peer tow, one-step `cast-off --init` and the age lifeboat.
- Does not own: the value API, the Tink keyset format (owned by
  `internal/crypto`), key escrow, Kubernetes Secret storage or Helm wiring.

## How it works

- `blob.go` seals and opens the envelope. KDF parameters and salt are stored in
  the envelope so a future default change can still open older blobs. Re-sealing
  on rotation keeps the salt and KEK, so the operator passphrase stays valid.
- `store.go` writes a 0600 file atomically inside a 0700 directory.
- `kube.go` stores the envelope in one Kubernetes Secret, creates it when
  missing and updates it with `resourceVersion`; it uses the pod service account
  token and is restricted by a Role to the envelope name.
- `service.go` holds the keyset and KEK only in memory while `underway`;
  `moor` wipes both. `tow` copies keyset + KEK + KDF parameters + salt from a
  trusted peer. `reload` re-opens a newer envelope with the loaded KEK so a
  rotation written by one replica reaches the others within seconds.
- `backup.go` uploads the encrypted envelope to S3 (`latest.json` + a
  timestamped copy) on init/rotation/import and startup; a failure is recorded
  in status, not rolled into the local save. `S3Backup.List` returns object
  metadata under the prefix, newest first, without reading object contents.
- `server.go` exposes `/v1/anchorage/*` behind a bearer token, plus open
  `/healthz` and `/readyz`. Readiness reports `anchorage_moored` until cast off.
  `GET /v1/anchorage/backups` returns envelope object metadata or
  `503 backup_disabled` when no sink is configured.
- `cmd/ans-backend/anchorage.go` runs the service; `cmd/ans/anchorage.go` is the
  operator client.

## Contracts

- Envelope: JSON with `format: ans-anchorage-1`, `version`, `kdf`, `salt`,
  `nonce`, `ciphertext`, `updated_at`.
- API error envelope: `{"error":{"code":"...","message":"..."}}`.
- Keyset transport is `application/octet-stream` with
  `X-Ans-Anchorage-Version`; no-store on `/v1`.
- Secret key is `keyset`; the envelope is the same JSON as the file store.
- States are `moored` and `underway`; the readiness reason is
  `anchorage_moored`.

## Gotchas

- Never log or expose the keyset, KEK, salt or passphrase. Status carries only
  IDs and version.
- `moor` is best-effort zeroization: Go may keep copies in the runtime.
- Full cold start is manual by design. There is no auto-unseal.
- The lifespan of the KEK is tied to the process; a towed replica receives it so
  rotation can still be persisted.
- Cluster-admin or a memory dump of an `underway` pod is outside the threat
  boundary.

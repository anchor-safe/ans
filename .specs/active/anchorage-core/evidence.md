# Anchorage core — evidence

Date: 2026-12-10
Branch: `feature/anchorage-core`

## Gates

| Gate | Result |
|---|---|
| `go build ./...` | pass |
| `go test ./internal/... ./cmd/... -count=1` | pass |
| `make verify` (`go vet` + `go test -race`) | pass |
| `make ui-check` (tsc + build + Vitest) | pass, 110 tests |
| `make helm-lint` | pass, 0 failed (no chart change) |
| manual CLI smoke (`smoke.log`) | pass |
| manual Compose stack: two replicas, restart, tow, cold start (`compose.log`) | pass |

## Compose

A two-replica Compose stack (`a` with `--init --passphrase-file`, `b` with
`--peers=http://a:8090`) was run against the built image:

- `a` went `underway`; `b` took a tow and matched `a`'s version and primary key.
- The data volume held `0600` ciphertext only.
- `docker compose restart a` came back `underway` (this exposed and fixed a
  non-idempotent `--init` that exited on an existing store).
- `docker compose stop a` left `b` serving from memory; `a` could `moor` and
  `cast off` after it returned.
- A cold start without a passphrase came up `moored` with the existing store,
  then `cast off` worked.

The profile itself is not committed yet; the Compose wiring is part of the
integration package.

## AC evidence

### AC-001 Keyset at rest is ciphertext

- `internal/anchorage/blob_test.go` — `TestSealOpenRoundTrip` checks the envelope format, KDF parameters, version, no plaintext substring, KEK and round trip; `TestOpenRejectsWrongPassphrase`, `TestOpenRejectsTamperedEnvelope`, `TestSealRejectsWeakPassphrase`, `TestKDFBounds`.
- `internal/anchorage/store_test.go` — `TestFileStoreRoundTrip` checks 0600 file, 0700 directory, overwrite and `ErrStoreEmpty`.
- `smoke.log` — the stored envelope is `ans-anchorage-1` with `version`, `kdf`, `salt`, `nonce`, `ciphertext`; mode `600`.

### AC-002 Moored and underway

- `internal/anchorage/service_test.go` — `TestInitCastOffAndMoor` covers init, repeated init, wrong passphrase, cast off, keyset read, moor and refusal while moored.
- `internal/anchorage/server_test.go` — `TestHealthAndReadinessStayOpen` checks `503 anchorage_moored` → `ready`; `TestCastOffKeysetReplaceAndMoor` checks the keyset is refused while moored, cast off, fetch, replace and moor again.
- `smoke.log` — `status` (underway) → `moor` (moored) → `cast-off` (underway).

### AC-003 Peer tow

- `internal/anchorage/service_test.go` — `TestTowFromPeer` starts a live peer, tows a moored replica, compares version/keyset and then replaces the keyset through the towed KEK.
- `internal/anchorage/server_test.go` — `TestTowEndpoint` checks the peer response contains keyset, KEK, KDF parameters and salt, and that a moored peer returns `409`.

### AC-004 Lifeboat recovery

- `internal/anchorage/service_test.go` — `TestLifeboatRecovery` exports an age lifeboat, unwraps it, imports with a new passphrase, compares the primary key ID and replaces the keyset afterwards.
- `internal/anchorage/server_test.go` — `TestLifeboatAndImport` covers the HTTP export and import path.
- `smoke.log` — `lifeboat` then `recover` returns `version: 2` with the same primary key.

### AC-005 Operator surface

- `cmd/ans/anchorage_test.go` — status decoding, error envelope, passphrase file handling.
- `cmd/ans-backend/anchorage_test.go` — store path, token resolution (flag/env/file) and passphrase file.
- `smoke.log` — `ans anchorage status|moor|cast-off|lifeboat|recover` against the running service.

## Manual smoke excerpt

```text
== status
state: underway
version: 1
primary key: 3126528980
== moor
state: moored
== cast off
state: underway
== lifeboat
lifeboat written to .../lifeboat.age
== recover
state: underway
version: 2
primary key: 3126528980
== store
600 .../anchorage-keyset.json
{"format":"ans-anchorage-1","version":2,"kdf":{"algorithm":"argon2id","time":3,"memory":65536,"threads":4},...
```

The service log contains only state and operation events; no passphrase, keyset or KEK appears.

## Limits

- This package is the service only: the value API still reads `--key-file`.
- Kubernetes Secret storage, TokenReview identity, Helm wiring, `--key-source=anchorage`, Compose profile and the end-to-end drill are the integration package.
- Full cold start is manual by design; there is no auto-unseal.
- Cluster-admin, node root and a memory dump of an `underway` pod are outside the threat boundary.

# Anchorage core — keyset custody service

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/module-context/context.md, cmd/module-context/context.md

## Scope Snapshot

- In scope: an independent Anchorage service that keeps the keyset encrypted at rest, holds it only in memory while `underway`, and serves it to trusted callers over an authenticated API.
- Out of scope: `ans-backend` key-source integration, Kubernetes Secret store, TokenReview, Helm chart, Compose profile and drills (next package), HA, dynamic secrets.

## Goal

Run one small service instead of putting `master.key` in a Kubernetes Secret. The service starts `moored`, an operator casts off with a passphrase, and only then does it serve the keyset. The keyset is never written in plaintext, and a live replica can take a restarted one in tow.

## Requirements

- RQ-001 Encrypt the keyset at rest with a passphrase-derived KEK (Argon2id + AES-256-GCM) in a versioned JSON envelope; store KDF parameters and salt.
- RQ-002 Expose `moored` and `underway` states; `cast-off` loads the keyset, `moor` drops it from memory.
- RQ-003 `GET /v1/anchorage/keyset` returns the keyset only while `underway`; `PUT` replaces it and bumps the version for rotation.
- RQ-004 `GET /v1/anchorage/status` returns state, version, primary key ID, key IDs and configured peers without any key material.
- RQ-005 Peer tow: a moored replica asks configured peers for keyset + KEK and becomes `underway` without operator input.
- RQ-006 Lifeboat: export the keyset age-encrypted to a recipient and import a recovered keyset with a new passphrase.
- RQ-007 Authenticate every `/v1` call with a bearer token; `/healthz` and `/readyz` stay open; readiness reports `anchorage_moored` when no key is loaded.
- RQ-008 Bound request bodies, disable caching, refuse weak passphrases, slow down failed cast-offs, and never log key material.
- RQ-009 Provide `ans-backend anchorage` to serve, and `ans anchorage status|cast-off|moor|lifeboat|recover` as the operator CLI.
- RQ-010 Support an optional TLS listener with a client CA for mTLS; token auth remains the application-level gate.

## Non-Goals

- Replacing key escrow or the S3 backup key lineage.
- Auto-unseal from a Secret; full cold start stays a manual operator action.
- Storing application secrets or dynamic credentials.
- Changing the ans value API or the keyset format itself.

## Acceptance Criteria

### AC-001 Keyset at rest is ciphertext

- Why: a Secret/etcd snapshot must not reveal the master key.
- **Given** an initialized Anchorage data directory, **When** it is read without the passphrase, **Then** only a JSON envelope with salt, nonce and ciphertext is present, and a wrong passphrase is rejected.
- Evidence: `internal/anchorage/blob_test.go`, `internal/anchorage/store_test.go`.

### AC-002 Moored and underway

- Why: the service must not serve keys before an explicit operator action.
- **Given** a fresh store, **When** the service starts, **Then** `/readyz` returns 503 with `anchorage_moored` and `/v1/anchorage/keyset` is refused; **When** an operator casts off, **Then** status is `underway` and the keyset is served; **When** the operator moors, **Then** the keyset is refused again.
- Evidence: `internal/anchorage/service_test.go`, `internal/anchorage/server_test.go`.

### AC-003 Peer tow

- Why: a restarted replica should not require a human.
- **Given** one replica `underway` and one `moored` with the first as a peer, **When** the moored replica tows, **Then** it becomes `underway` with the same version and keyset.
- Evidence: `internal/anchorage/service_test.go`, `internal/anchorage/server_test.go`.

### AC-004 Lifeboat recovery

- Why: losing the store must not mean losing the data.
- **Given** an `underway` service and an age identity, **When** a lifeboat is exported and the store is destroyed, **Then** importing the decrypted lifeboat with a new passphrase restores the same key IDs.
- Evidence: `internal/anchorage/service_test.go`.

### AC-005 Operator surface

- Why: the whole point is removing the key Secret from the normal install.
- **Given** a running service, **When** an operator uses `ans anchorage status|cast-off|moor|lifeboat|recover`, **Then** each command performs its API action and prints the resulting state without printing key material.
- Evidence: `cmd/ans/anchorage_test.go`, `cmd/ans-backend/anchorage_test.go`.

## Assumptions

- A compromised cluster-admin or a memory dump of an `underway` replica is outside this package's threat boundary.
- The keyset is the existing Tink cleartext keyset; Anchorage wraps it and does not change its format.
- File storage is enough for this package; the Kubernetes Secret store lands with the integration package.
- Release stays at 0.7.0; no tag or push.

## Open Questions

none — states, names and the core/integration split were agreed.

# internal/authn — local users and login sessions

## Purpose

Owns local username/password credentials and password-login sessions. It is
authentication only; authorization stays in `authz`, and every session still
uses a bearer token.

## Responsibilities

- Owns: `User`/`Session` types, Argon2id hashing and verification, password
  policy, temporary passwords, lockout state helpers and the `Store` contract.
- Does not own: HTTP routes, identity bindings, cookies, OIDC/LDAP, MFA or
  storage implementations (bbolt/Raft).

## How it works

- A `User` is linked one-to-one to an `authz.Identity` and stores only an
  Argon2id hash. `Source` is `local`; `external_issuer`/`external_subject` are
  reserved for a future OIDC/LDAP mapping and are not used for login.
- Usernames are normalized to lower case and must be 3–128 characters.
- `HashPassword` uses Argon2id with a random 16-byte salt (32 MiB, 3 passes,
  2 lanes) and the standard `$argon2id$...` encoding. `VerifyPassword` is
  constant-time and bounds the stored parameters before allocating.
- `DummyHash` is verified for unknown usernames so timing does not reveal
  account existence. `ValidatePassword` requires 12–1024 bytes.
- `RegisterFailure`/`RegisterSuccess` maintain the replicated lockout fields;
  the API decides the threshold and window.
- A `Session` stores only the token hash, the user and identity IDs, the user's
  session epoch, the method and the expiry. Password change/reset/disable bump
  the epoch and delete sessions; logout deletes one.
- Sessions are replicated for HA but **must not** be written into S3 backup
  documents. The Raft FSM snapshot includes them so a snapshot restore keeps
  logins within their TTL.

## Key files

- `authn.go` — types, username rules, store contract, views.
- `password.go` — Argon2id, policy, temporary passwords, dummy hash.
- `storetest/storetest.go` — store contract suite used by bbolt and Raft.

## Public contracts

- `Store`: `ListUsers`, `GetUser`, `GetUserByUsername`, `GetUserByIdentity`,
  `PutUser`, `DeleteUser`, `ListSessions`, `GetSession`, `PutSession`,
  `DeleteSession`, `DeleteUserSessions`.
- `AuditedStore`: user put/delete with an atomic audit event.
- Errors: `ErrNotFound`, `ErrUsernameTaken`, `ErrIdentityLinked`.

## Gotchas

- Never log or audit a password, temporary password or hash.
- Never make a session token retrievable; only its hash is stored.
- Keep sessions out of backup documents; include users and hashes.
- A changed hash or epoch must invalidate every existing session.
- Argon2id is memory-hard: the API limits concurrent verifications to two.

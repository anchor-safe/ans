# Authentication and Authorization

Every `/v1` call carries a bearer token. The token resolves to a principal: the root credential from configuration or a replicated identity with project, `project/env`, `project/env/secret`, or default-viewer access. The backend authorizes each operation; the UI and CLI only reflect the result.

## Roles

| Role | Scope | Allows |
|---|---|---|
| `viewer` | one project, one `project/env`, or one `project/env/secret` | list, read, reveal, resolve |
| `viewer` (default) | every project, environment and secret, including future ones | list, read, reveal, resolve; editor bindings add write |
| `editor` | one project, one `project/env`, or one `project/env/secret` | viewer, plus create/replace/delete secrets and fields; a project editor also creates/deletes environments |
| `admin` | global | everything, including identity management |
| root | global | everything; comes from config, cannot be revoked through the API |

A project without a binding is invisible to a non-admin: it is absent from `GET /v1/projects` and direct access returns `403 forbidden`. An environment binding makes the project visible but returns only that environment; a secret binding returns only that secret. Project, environment and secret grants are additive: the stronger role wins, so a secret viewer never downgrades a project editor. Access stops at the secret; there is no per-field role. Creating or deleting an environment needs a project editor; creating a secret inside an environment needs a project or environment editor.

An identity can opt into a **viewer-by-default** baseline (`default_viewer: true`). It reads and reveals every project without per-project bindings, including projects created later. A project, environment or secret `editor` binding is the only write override: the identity edits that scope and stays read-only everywhere else. There are no per-project exclusions in this version, and the flag is opt-in: an identity without it keeps exact-binding, deny-by-default behavior. Admin and root ignore the baseline and remain editors everywhere.

## Bootstrap access

There is no user database and no bootstrap username or password: every caller
presents a bearer token. The first administrator is the root token from
configuration. The Helm chart generates it (unless `token` is set) and stores it
in the `<fullname>-token` Secret, which is `ans-anchor-safe-token` for a release
named `ans`:

```bash
kubectl -n argocd get secret ans-anchor-safe-token \
  -o jsonpath='{.data.token}' | base64 -d; echo
```

Paste that token into the UI login page, or pass it to the CLI:

```bash
export ANS_TOKEN="$(kubectl -n argocd get secret ans-anchor-safe-token \
  -o jsonpath='{.data.token}' | base64 -d)"
ans --backend https://ans.example.com/ans --token "$ANS_TOKEN" projects
```

With the chart's default ClusterIP Service, reach the UI through a port-forward
and include the configured base path:

```bash
kubectl -n argocd port-forward svc/ans-anchor-safe 18080:80
# open http://127.0.0.1:18080/ans/ and paste the token
```

The root token never expires, has full access (identities, audit, backups,
escrow) and cannot be revoked through the API. Rotate it by changing the Secret
value and restarting the StatefulSet. Treat it as break-glass: create a personal
admin identity for daily use and scoped identities for people and services:

```bash
ans --token "$ANS_TOKEN" token create --name alice --admin
ans --token "$ANS_TOKEN" token create --name bob --env payments/dev:viewer
```

If every scoped admin is lost, the root token still works.

## Tokens

- Created by an admin; the secret is returned exactly once and stored only as a SHA-256 hash. There is no retrieval endpoint: rotate the identity to issue a replacement.
- A token can have a finite lifetime or be explicitly perpetual (`expires_in: 0` / `--no-expiry`).
- New tokens default to **90 days**. The expiry is enforced on every request; an expired token returns `401` and emits an `auth_expired` deny audit event.
- Revocation and rotation are immediate and apply on every node. Rotation returns a new token once and invalidates the old one; the UI shows it in a non-dismissible dialog.
- Scoped identities and their hashes are replicated with Raft, so a failover does not change access.
- The root token is the break-glass credential: rotating it means changing configuration and restarting. It has no expiry.

| Request | Result |
|---|---|
| `expires_in` omitted on create | now + 90 days |
| `expires_in: 0` | never expires |
| `expires_in: 3600` | now + 1 hour |
| `expires_in` negative or over 10 years | `400 invalid_argument` |
| `expires_in` omitted on update | keep the current expiry |
| rotate without `expires_in` | perpetual stays perpetual; finite resets to 90 days |

## Managing access

```bash
# root, from the chart Secret or --token
export ANS_TOKEN=$(kubectl -n argocd get secret ans-anchor-safe-token -o jsonpath='{.data.token}' | base64 -d)

# a viewer for one team, expiring after 30 days
ans token create --name alice --project payments:viewer --expires-in 720h

# an editor for one environment
ans token create --name bob --env payments/dev:editor

# an editor for one secret
ans token create --name carol --secret payments/dev/database:editor

# a long-lived service token (explicitly never expires)
ans token create --name argocd-plugin --project payments:viewer --env billing/prod:viewer --secret billing/prod/database:viewer --no-expiry

# inspect expiry and rotate a leaked token
ans token list
ans token rotate <id>
ans token revoke <id>
```

Enable **Viewer on all projects** when creating an identity in the web UI (or send `default_viewer: true` to `POST /v1/identities`). Add editor bindings only for the projects, environments or secrets the identity may change. The CLI creates exact scoped bindings; it does not expose the default-viewer flag in this version.

Backup and key-escrow administration (`/v1/backups/*`, `/v1/key-escrow/*` and the Backups page) is admin-only. S3 credentials are configuration/Secret data, never an identity permission or a UI field.

Audit read (`GET /v1/audit` and the Audit page) is admin-only. It returns value-free events only: no values, tokens, keys or plaintext. Successful allow operations fail closed if their audit append cannot commit; a denied operation still returns its denial.

Identity create and rotate write the identity and its audit event atomically: a failed audit append returns `503` without creating a token, and a failed rotation leaves the old token valid. Denied-operation audit is best-effort and bounded; a dropped deny event does not change the `401`/`403` response.

Give each person their own token. Do not hand out the root token: it can read every project and manage identities.

## The Argo CD plugin

- Use a service identity with `viewer` on the projects, environments or secrets that Argo instance renders; `resolve` only needs read access.
- Do not give the plugin an admin token: an admin can write, delete and mint tokens.
- If one Argo instance renders projects from several teams, either run separate Argo instances or scope the token to the union and accept that the repo-server can read them all. Per-application scoping is a follow-up feature.

## Upgrade order

This release changes the storage schema to 4 (project index with environments, one record per secret) and the placeholder grammar. It has no migration path:

1. Back up `data/` and `devkeys/`.
2. Stop the old stack, start the new version with a fresh data directory, and recreate projects, environments and secrets.
3. Update manifests to `ans:<project>/<env>/<secret>#<field>` before syncing.
4. Verify the root token, then create scoped identities. Manage identities only after every pod runs the new version.

## Residual risks

- A scoped token that leaks exposes only its bound projects, environments or secrets; a **default viewer** token exposes every secret in the workspace (read and reveal), and a leaked root token exposes everything.
- Roles are per project, environment or secret, not per field; a viewer sees every field of a bound secret.
- A default viewer is not a metadata-only role: it can reveal values. Use it for read-only observers and auditors, not as a way to hide values.
- A backup object contains encrypted records, identities and token hashes. It is useless without the keyset; keep the key in a separate system and never in the backup bucket.
- `insecure_skip_verify` disables S3 TLS certificate checking and removes MITM protection. It is off by default, explicit, and visible in redacted config; prefer a custom CA for internal endpoints.
- Key escrow wraps the keyset to a public age recipient; the private identity is restore-only and never reaches the server, S3 or the UI. Losing the identity loses the escrow path.
- There is no automatic expiry cleanup or last-used tracking. Expired identities stay listed until revoked; rotate or extend them deliberately. Perpetual tokens and the root token do not expire.
- The plugin's values pass through Argo's renderer and cache; authorization limits which projects or secrets it can read, not what Argo does with them.

## Failure codes

| Code | Meaning | Action |
|---|---|---|
| `unauthenticated` | missing, unknown, revoked or expired token | reissue or rotate the token |
| `forbidden` | authenticated, wrong role or project | ask an admin for a binding |
| `not_ready` | identity state unavailable (no quorum) | retry |
| `schema_unsupported` | a pre-schema-4 project is present | start with a fresh store; old data is not migrated |

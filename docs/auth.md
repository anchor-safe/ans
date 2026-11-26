# Authentication and Authorization

Every `/v1` call carries a bearer token. The token resolves to a principal: the root credential from configuration or a replicated identity with project bindings. The backend authorizes each operation; the UI and CLI only reflect the result.

## Roles

| Role | Scope | Allows |
|---|---|---|
| `viewer` | one project | list, read, reveal, resolve |
| `editor` | one project | viewer, plus create, replace and delete fields |
| `admin` | global | everything, including identity management |
| root | global | everything; comes from config, cannot be revoked through the API |

A project without a binding is invisible to a non-admin: it is absent from `GET /v1/projects` and direct access returns `403 forbidden`.

## Tokens

- Created by an admin; the secret is returned exactly once and stored only as a SHA-256 hash.
- Revocation is immediate and applies on every node.
- Scoped identities and their hashes are replicated with Raft, so a failover does not change access.
- The root token is the break-glass credential: rotating it means changing configuration and restarting.

## Managing access

```bash
# root, from the chart Secret or --token
export ANS_TOKEN=$(kubectl -n argocd get secret ans-anchor-safe-token -o jsonpath='{.data.token}' | base64 -d)

# a viewer for one team
ans token create --name alice --project payments:viewer

# an editor for another
ans token create --name bob --project billing:editor

# a service token for the Argo CD plugin (read-only, only the projects it renders)
ans token create --name argocd-plugin --project payments:viewer --project billing:viewer

ans token list
ans token revoke <id>
```

Give each person their own token. Do not hand out the root token: it can read every project and manage identities.

## The Argo CD plugin

- Use a service identity with `viewer` on the projects that Argo instance renders; `resolve` only needs read access.
- Do not give the plugin an admin token: an admin can write, delete and mint tokens.
- If one Argo instance renders projects from several teams, either run separate Argo instances or scope the token to the union and accept that the repo-server can read them all. Per-application scoping is a follow-up feature.

## Upgrade order

Identity commands are new to the Raft log. Manage identities only after every pod runs the new version:

1. Upgrade the StatefulSet and wait for all pods to be ready.
2. Verify the root token still works.
3. Create scoped identities.

## Residual risks

- A scoped token that leaks exposes only its bound projects; a leaked root token exposes everything.
- Roles are per project, not per field; a viewer sees every field of a project.
- There is no expiry or automatic rotation in this version; revoke and recreate.
- The plugin's values pass through Argo's renderer and cache; authorization limits which projects it can read, not what Argo does with them.

## Failure codes

| Code | Meaning | Action |
|---|---|---|
| `unauthenticated` | missing, unknown or revoked token | reissue the token |
| `forbidden` | authenticated, wrong role or project | ask an admin for a binding |
| `not_ready` | identity state unavailable (no quorum) | retry |

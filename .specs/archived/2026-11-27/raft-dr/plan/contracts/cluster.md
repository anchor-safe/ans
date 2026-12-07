# Raft Membership Contract

## Read

`GET /v1/cluster` remains the read-only status: `cluster_id`, `store_id`, `leader`, `term`, `applied_index`, `members`.

## Add a voter

```http
POST /v1/cluster/voters
{
  "id": "ans-anchor-safe-2",
  "address": "ans-anchor-safe-2.ans-anchor-safe-headless:8300",
  "api_url": "http://ans-anchor-safe-2...:8080"  // optional catch-up probe
}
```

- Admin-only, leader-forwarded.
- Refuses duplicate id/address, more than three voters, empty/malformed fields, or no leader.
- `api_url` is optional; when supplied its host MUST match the voter `address` host (the bearer token is only sent to that peer).
- Returns `202` with `{added: true, catching_up: true}` when the configuration is committed. If `api_url` is supplied, the server polls the new member until it reports the leader's applied index (bounded timeout) and returns `200` only then.
- Audit event: `cluster_add_voter`.

## Remove a voter

```http
POST /v1/cluster/voters/{id}/remove
{ "dead": true }
```

- Admin-only, leader-forwarded, one change at a time.
- `dead: true` is the operator's confirmation that the node is gone; the API does not silently remove a healthy member.
- Refuses the last voter, a removal that would leave fewer than two voters, an unknown id, or no leader.
- Removing the current leader transfers leadership first and waits for a new leader; if no transfer target exists, it fails closed.
- Audit event: `cluster_remove_voter`.

## Leader transfer

```http
POST /v1/cluster/leader-transfer
{ "id": "ans-anchor-safe-1" }
```

- Admin-only; target must be a current voter. Audit event: `cluster_leader_transfer`.

## CLI

- `ans cluster add-voter --id ... --address ... [--api-url ...]`
- `ans cluster remove-voter --id ... --dead`
- `ans cluster transfer-leader --id ...`
- Commands print the resulting member list; no secret material.

## Errors

| HTTP | Code | Meaning |
|---|---|---|
| 403 | `forbidden` | not root/admin |
| 409 | `conflict` | duplicate, last voter, below quorum, unknown id |
| 503 | `not_ready` | no leader or configuration unavailable |
| 400 | `invalid_argument` | malformed id/address |

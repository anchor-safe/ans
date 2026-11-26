# Cluster Status Contract

## Scope

- Related acceptance IDs: `AC-001`, `AC-005`, `AC-007`, `AC-010`, `AC-015`, `AC-016`
- Related decision IDs: `DEC-004`, `DEC-005`, `DEC-008`, `DEC-010`

## API-001 `GET /v1/cluster`

- Purpose: report replicated identity and Raft membership so operators and tests can observe leadership without reading secrets.
- Trigger: `GET /v1/cluster` with the standard bearer token.
- Inputs: none.
- Outputs:
  - `cluster_id` - string, the replicated cluster identity; empty before `init_meta` is applied.
  - `store_id` - string, the replicated store identity used in the AAD.
  - `leader` - member ID string, or `null` when no leader is known.
  - `term` - integer, current Raft term.
  - `applied_index` - integer, last index applied to the FSM.
  - `members` - array of `{id, address, voter, leader}`; `leader` is true for at most one member.
- Errors:
  - `401 unauthenticated` - missing or wrong token.
  - `503 key_unavailable` - the node has no keyset loaded.
  - The endpoint returns `200` with `leader: null` during an election; it never returns a stale leader.
- Idempotency / Ordering: safe and repeatable; each call reflects the node's current view.
- Notes:
  - No secret values, no key material, no certificate material.
  - `Cache-Control: no-store`.
  - A node that is bootstrapping reports `applied_index: 0`, empty identity and `leader: null`.

## API-002 Forwarding Behavior

- Purpose: define what a client sees when it addresses a non-leader.
- Trigger: any `/v1` request other than `/v1/cluster` arriving at a follower.
- Behavior:
  - the follower forwards the request to the leader discovered at request time, preserving method, path, body and `Authorization`;
  - the response is returned unchanged;
  - a leader that loses leadership mid-request causes a retryable `503` with `code: not_ready`, never a local write;
  - forwarding never loops: a node that believes it is the leader never forwards.
- Errors: `503 not_ready` when no leader is known or leadership cannot be verified.
- Related acceptance IDs: `AC-002`, `AC-015`, `AC-016`

## API-003 Readiness

- `GET /readyz` (unauthenticated) returns:
  - `200 {"status":"ready"}` - FSM open, key loaded, Raft running; the node can serve or forward.
  - `503 {"status":"not_ready","reason":"key_missing"}` - no keyset.
  - `503 {"status":"not_ready","reason":"raft_bootstrapping"}` - no applied meta yet.
  - `503 {"status":"not_ready","reason":"raft_unavailable"}` - Raft stopped or the FSM failed.
- `no_leader` is **not** a readiness reason: followers stay ready and return a retryable API error, so the Service keeps all endpoints.
- Related acceptance IDs: `AC-010`, `AC-016`

## Notes

- The endpoint is additive; all existing API behavior is unchanged.
- `/v1/cluster` requires the same token as value endpoints because membership and identity are operational data.

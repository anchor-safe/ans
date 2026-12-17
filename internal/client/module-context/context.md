# internal/client — typed Anchor Safe HTTP client

## Purpose

Provide the typed client used by the CLI, CMP resolver and tests.

## Responsibilities

- Owns: project/environment/secret/field/token/cluster requests, project summaries with visible envs, resolve, application ref
  registration and API error decoding.
- Does not own: rendering, storage or authorization.

## How it works

- `New` validates the base URL and stores the bearer token.
- `Resolve` sends a distinct ref batch; `RegisterApplicationRefs` posts an
  application/source and value-free ref list.
- `CreateIdentityWithCapabilities` sends the additive `can_register_apps` field;
  `CreateIdentity` keeps the previous signature and defaults it to false.
- Errors decode the shared `{error:{code,...}}` envelope into `client.Error`.

- Typed methods cover `Check` (`POST /v1/check`), `SecretRefs` (`GET .../refs`), `UpsertUsage` (`POST /v1/usages`) and `CopySecret` (`POST .../copy`); error mapping keeps `*Error` status/code/details for callers.

## Key files

- `client.go`.

## Contracts

- Timeout 60s; `Authorization: Bearer`.
- `RegisterApplicationRefs` is idempotent; empty refs clear the source.
- `IsNotFound`/`IsUnauthenticated` map common statuses.

## Gotchas

- Never log the token or values.
- Registration is best-effort in the caller; the method returns transport/API
  errors without retrying.

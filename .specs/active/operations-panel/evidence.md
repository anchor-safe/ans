# Evidence — read-only operations panel

Date: 2026-12-10
Branch: `feature/operations-panel`
Release target: 0.7.0

## Gates

| Gate | Command | Result |
|---|---|---|
| UI build | `npm run build` in `ui/` | pass |
| UI tests | `npm test` in `ui/` | pass — 23 files, 107 tests |
| Spec gate | `speckeep check operations-panel` | ready after task close |

## AC-001 Cluster assembly

- `/operations` shows leader, term, applied index, voter count and member rows.
- A missing leader renders `cluster degraded` instead of a success state.
- `ui/src/pages/Operations.test.ts` covers both states.

## AC-002 Key and readiness state

- The page shows primary/key IDs, maintenance, last re-encrypt and readiness/reason.
- `Operations.test.ts` covers ready and `not_ready` with `key_mismatch`.

## AC-003 Read-only access boundary

- `/operations` is wrapped in `RequireAdmin`.
- A scoped user is redirected to `/projects`; `Operations.test.ts` asserts the redirect.
- The page has no mutation buttons and links to `/backups` only.

## Notes

- No backend contract changes; the page consumes `/v1/cluster`, `/v1/keys/status`, `/readyz`, `/v1/backups/status` and `/v1/key-escrow/status`.
- Per-node liveness and Kubernetes pod health remain out of scope.

# Local users and password login — evidence

## Gates

- `make verify` (go vet + `go test -race ./...`) — pass.
- `make ui-check` (tsc, Vite build, Vitest 116 tests) — pass.
- `make helm-lint` incl. `test/helm/auth-password-render.sh` — pass.
- `test/helm/plugin-token-bootstrap.sh` — pass.

## Live k3s smoke (release `ans`, image `0.7.0-test5`)

From `live-smoke.log`:

- `/v1/auth/methods` reports `token` and `password`.
- Admin creates a user with an inline user identity and a one-time temporary password.
- First login returns `must_change_password=true`; `/v1/projects` is blocked with
  `password_change_required` until the password changes.
- Password change returns a new token; `/v1/me` is 200 and
  `demo/dev/main#value` reads `k3s-070-value`.
- Disabling the user makes the session return 401; the root token still returns 200.
- Both StatefulSets run `0.7.0-test5`; the Argo plugin still reads
  `k3s-070-value`; cluster health is quorum 3/3.

The temporary password and session tokens are intentionally absent from the log.

## Fresh-session retry (AC-011)

- `internal/api/auth_password_test.go` wraps the store so the first session lookup
  misses, then asserts `/v1/me` succeeds through the bounded retry.
- Live run without a delay after login: `/v1/me` 200 and the secret read succeeds.
- Invalid tokens still fail after the 300 ms window; single-node deployments skip
  the wait because `Leader` is nil.

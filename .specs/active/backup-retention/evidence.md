# Evidence — backup retention

Date: 2026-12-10
Branch: `feature/backup-retention`
Release target: 0.6.1

## Gates

| Gate | Command | Result |
|---|---|---|
| Go tests | `go test -race ./...` | pass |
| Go vet | `go vet ./...` | pass |
| staticcheck | `staticcheck ./...` | pass |
| govulncheck | `govulncheck ./...` | no called vulnerabilities |
| UI build | `npm run build` in `ui/` | pass |
| UI tests | `npm test` in `ui/` | pass — 22 files, 104 tests |
| Helm lint/render | `helm lint deploy/helm`; `test/helm/plugin-token-bootstrap.sh` | pass — 0.6.1 chart |
| Kubeconform | `helm template ... | kubeconform -strict` | 11 valid, 0 invalid |
| Images | backend and plugin `docker build` | pass |

## AC-001 Opt-in configuration

- Defaults are `maxSnapshots=0`, `maxAge=0`, `minSnapshots=2`; `RetentionPolicy.Enabled()` is false.
- Config tests cover env bindings, defaults and validation (`minSnapshots >= 1`, no negative values, no floor above max).
- A run without limits performs no list/delete.

## AC-002 Safe pruning

- `internal/backup/retention_test.go` covers disabled, count, age, minimum floor, scope isolation, incomplete pairs and delete failure.
- Pruning targets `prefix/<current-cluster-id>/` only and requires a complete snapshot+manifest pair.
- Delete failures leave `ok=true` with `retention_error`, while `pruned` counts complete pairs removed.

## AC-003 Observable status

- `backup.Status.Retention` exposes max snapshots, max age, minimum floor and enabled state.
- `RunStatus.Pruned` and `RunStatus.RetentionError` are returned by `/v1/backups/status`.
- `ui/src/pages/Backups.test.ts` asserts policy text, minimum floor and pruned count.

## AC-004 MinIO drill

Local backend with MinIO:

- `maxSnapshots=2`, `minSnapshots=2`, `maxAge=0`.
- Three successful runs produced three snapshot/manifest pairs; run 3 reported `pruned:1`.
- MinIO `ans-backups/ans-retention/<store-id>/...` retained exactly the two newest pairs (4 objects).
- The newest pair restored; `demo/dev/main#value` returned `retention-ok` after restore.

## Notes

- Retention is disabled by default; production recommendation is `30` snapshots, `2160h` max age and `minSnapshots=2`.
- S3 credentials need `DeleteObject` only when retention is enabled.

# Evidence — keyset rotation

Date: 2026-12-10
Branch: `feature/key-rotation`
Release target: 0.7.0

## Gates

| Gate | Command | Result |
|---|---|---|
| Go tests | `go test -race ./...` | pass |
| Go vet | `go vet ./...` | pass |
| staticcheck | `staticcheck ./...` | pass |
| govulncheck | `govulncheck ./...` | no called vulnerabilities |
| UI build/tests | `npm run build`; `npm test` | pass — 22 files, 104 tests |
| Helm lint/render | `helm lint deploy/helm`; `test/helm/plugin-token-bootstrap.sh` | pass — 0.7.0 chart |
| Kubeconform | `helm template ... | kubeconform -strict` | 11 valid |
| Images | backend and plugin `docker build` | pass |

## AC-001 Additive rotation

- `crypto.RotateFile` adds a new AES-256-GCM key, promotes it and preserves the old key.
- Tests verify old index ciphertext still decrypts after rotation and new ciphertext uses the new primary.
- `ans-backend key info` printed both key IDs during the drill.

## AC-002 Backup lineage

- Backup manifests now include non-secret Tink `key_ids`.
- `Verify` accepts a rotated keyset when every manifest key ID is present; legacy manifests still use the full fingerprint.
- Drill: a backup created before rotation restored successfully with the rotated keyset (`proof/rotation.log`).
- Existing `TestServiceRunAndSkip` in `internal/keyescrow` covers re-escrow after the keyset changes.

## AC-003 Re-encryption

- Admin routes `/v1/keys/status` and `/v1/keys/reencrypt` are leader-forwarded.
- Value routes return `503` while `maintenance=true`.
- Drill: rotation, restart, re-encrypt reported `projects:1`, `reencrypted:1`; the field remained readable and the raw index key ID matched the new primary.
- API test `TestKeyReencryptRotatesCiphertext` covers the same path on a bbolt store and asserts both index and secret ciphertext use the new primary key ID.
- `TestRequireActiveBlocksValueRoutesDuringMaintenance` asserts value routes return `503` while maintenance is active.

## AC-004 Retirement safety

- `ans-backend key retire` scans live bbolt records and backup manifest key IDs.
- `TestKeyRetireRefusesLiveKey` proves retirement refuses a key still present in live records.
- Drill (`proof/rotation.log`): retirement against the restored pre-rotation backup was refused as live data; retirement with the rotation backup inventory was refused because the old backup still referenced the key.
- With an empty backup prefix, the same command retired the old key and `key info` showed only the new primary.
- Primary-key retirement is refused.

## Drill summary

- Started a local backend with MinIO backup, created `demo/dev/main#value`, and took a backup.
- Rotated the key file (`1650847385` → `1167962430`), restarted with both keys.
- Re-encrypted the store; value stayed `rotation-proof`; the API reported `projects:1`, `reencrypted:1`, and the key-ID assertions cover both index and secret records.
- Restored the pre-rotation backup with the rotated keyset.
- Verified retirement refusal while the backup still referenced the old key.

## Raw drill

The MinIO rotation drill log is `.specs/active/key-rotation/proof/rotation.log`; it records key IDs, status, re-encrypt result, old-backup restore, live-data retirement refusal and backup-inventory refusal.

## Three-node Raft drill

- Compose `raft3` with three voters; all nodes loaded the rotated keyset and reported the same primary/key IDs.
- Re-encrypt was started through a follower (`202`) and completed on the leader with `projects:1, reencrypted:1`.
- Reads succeeded from all three nodes after re-encryption.
- After stopping the leader, `node2` became leader and reads still returned the value.
- Raw log: `.specs/active/key-rotation/proof/raft3.log`.

## Not Verified

- Kubernetes Secret replacement was simulated by replacing the shared Compose key file and restarting all nodes; a live Kubernetes Secret rollout is still an operator acceptance step.
- Raft log compaction before old-key retirement is documented as an operator precondition, not automated.

## Notes

- Kubernetes key Secret update and all-node restart remain operator steps; the backend cannot write the Secret.
- Re-encryption state is local to the serving leader; old keys remain, so a leader change or failed run is retryable and does not make data unreadable.
- Retirement is explicit because the backend cannot mutate the Kubernetes Secret. `--force` is required only when backup inventory is unavailable or legacy.

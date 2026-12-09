# Fix Raft leader forwarding and prepare 0.5.1

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/store/raft/module-context/context.md, internal/api/module-context/context.md, deploy/helm/module-context/context.md
Baseline: worktree:32e94649cc1bcfe6

## Goal

Ship 0.5.1 with the leader-forwarding fix: followers must forward HTTP to the
advertised DNS name, not a pod IP resolved at startup, and the release metadata
must point at 0.5.1.
Out: no new features, no Raft algorithm or API contract changes beyond the
advertise address.

## Acceptance Criteria

- AC-001 Given a leader change or StatefulSet rollout, When a follower forwards an API request, Then it dials the advertised DNS name and the ingress returns 200 for every replica.
- AC-002 Given a secret change, When the refresh runs, Then Argo receives a hard refresh for the registered application with `decision=allow`, and the new value reaches the workload.
- AC-003 Given the release metadata, When the version gate and chart checks run, Then chart, app, plugin and image tags are 0.5.1 and docs, e2e and install notes agree.

## Scope

- In: `internal/store/raft/node.go`, `internal/store/raft/node_test.go`, `internal/api/forward.go`, `deploy/helm/templates/NOTES.txt`, `deploy/helm/Chart.yaml`, `deploy/helm/values.yaml`, `deploy/plugin/versions.env`, `README.md`, `docs/argo.md`, `docs/raft.md`, `docs/release.md`, `test/e2e-kind/run.sh`, `test/e2e-kind/raft.sh`, `test/helm/plugin-token-bootstrap.sh`, `internal/store/raft/module-context/context.md`, `internal/store/raft/module-context/changelog/2026-12-09-124500-leader-advertise-name.md`, `internal/api/module-context/changelog/2026-12-09-124500-leader-advertise-name.md`, `deploy/helm/module-context/changelog/2026-12-09-124652-release-0.5.1.md`, `deploy/plugin/module-context/changelog/2026-12-09-124652-release-0.5.1.md`, `test/module-context/changelog/2026-12-09-124652-release-0.5.1.md`, `.speckeep/changelog/2026-12-09-124652-release-0.5.1.md`
- Out: backend API changes, Raft membership/bootstrap, chart values beyond version tags.

## Tasks

- [x] T1.1 Advertise the configured Raft DNS name from the stream layer. Touches: internal/store/raft/node.go
      Proof: code internal/store/raft/node.go
- [x] T1.2 Add a unit test for the advertised name. Touches: internal/store/raft/node_test.go
      Proof: test internal/store/raft/node_test.go TestStreamLayerKeepsAdvertiseName
- [x] T1.3 Log the forwarding target and error on failure. Touches: internal/api/forward.go
      Proof: code internal/api/forward.go
- [x] T1.4 Replace the chart note that asks for `ans.yaml` with `plugin.name` and a repo-server restart. Touches: deploy/helm/templates/NOTES.txt
      Proof: code deploy/helm/templates/NOTES.txt
- [x] T1.5 Move chart/app/plugin and image tags to 0.5.1. Touches: deploy/helm/Chart.yaml, deploy/helm/values.yaml, deploy/plugin/versions.env, README.md, docs/argo.md, docs/raft.md, docs/release.md, test/e2e-kind/run.sh, test/e2e-kind/raft.sh, test/helm/plugin-token-bootstrap.sh
      Proof: command exit=0 test/helm/versions.sh
- [x] T1.6 Record the release in module changelogs and the Raft context. Touches: deploy/helm/module-context/changelog/2026-12-09-124652-release-0.5.1.md, deploy/plugin/module-context/changelog/2026-12-09-124652-release-0.5.1.md, test/module-context/changelog/2026-12-09-124652-release-0.5.1.md, .speckeep/changelog/2026-12-09-124652-release-0.5.1.md, internal/store/raft/module-context/context.md, internal/store/raft/module-context/changelog/2026-12-09-124500-leader-advertise-name.md, internal/api/module-context/changelog/2026-12-09-124500-leader-advertise-name.md
      Proof: docs deploy/helm/module-context/changelog/2026-12-09-124652-release-0.5.1.md
- [x] T1.7 Run the version gate, Go tests and chart checks. Touches: internal/store/raft/node_test.go
      Proof: command exit=0 go test ./internal/store/raft ./internal/api ./test/filter ./internal/generate ./cmd/ans
- [x] T1.8 Verify the fix on the test cluster after a leader change. Touches: internal/store/raft/node_test.go
      Proof: manual .specs/active/leader-forward-address/evidence.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.2, T1.8
- AC-002 -> T1.8
- AC-003 -> T1.4, T1.5, T1.6, T1.7

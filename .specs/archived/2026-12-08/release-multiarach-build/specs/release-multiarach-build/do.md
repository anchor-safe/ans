# Cross-compile multi-arch release images

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, deploy/backend, deploy/plugin
Baseline: worktree:77716a77208be205

## Goal

Make `linux/amd64,linux/arm64` release builds finish inside the workflow timeout:
build Go and the UI on the build platform with `GOARCH=$TARGETARCH`, and pick
Helm/Kustomize by target arch instead of hardcoding amd64.
Out: changing supported platforms, image contents or runtime behavior.

## Acceptance Criteria

- AC-001 Given buildx with `TARGETARCH`, When the backend image builds, Then Go and the UI run on `$BUILDPLATFORM` and the binary targets `$TARGETARCH`.
- AC-002 Given the plugin image, When it builds for amd64 or arm64, Then `ans`, `helm` and `kustomize` are all for the target architecture.
- AC-003 Given local amd64 builds, When they complete, Then both images run the expected binaries.
- AC-004 Given the release workflow, When the tag is re-run, Then the backend/plugin builds complete within the 45m limit.

## Scope

- In: `deploy/backend/Dockerfile`, `deploy/plugin/Dockerfile`, `deploy/plugin/module-context/context.md`, `deploy/plugin/module-context/changelog/2026-12-08-230934-release-multiarach-build.md`, `docs/release.md`
- Out: workflow platform changes, version bump, runtime code, image contents.

## Tasks

- [x] T1.1 Cross-compile the backend: build UI/Go on `$BUILDPLATFORM`, pass `TARGETARCH`, keep the final Alpine image target-native. Touches: deploy/backend/Dockerfile
      Proof: code deploy/backend/Dockerfile
- [x] T1.2 Cross-compile the plugin and select Helm/Kustomize by `TARGETARCH` in a build-platform tools stage. Touches: deploy/plugin/Dockerfile
      Proof: code deploy/plugin/Dockerfile
- [x] T1.3 Build and inspect both images for amd64 and verify the target binaries; check the arm64 build inputs. Touches: deploy/backend/Dockerfile, deploy/plugin/Dockerfile
      Proof: command exit=0 docker buildx build --platform linux/arm64
- [x] T1.4 Record the change and run the chart/image checks. — Touches: deploy/backend/Dockerfile, deploy/plugin/Dockerfile, deploy/plugin/module-context/changelog/2026-12-08-230934-release-multiarach-build.md
      Proof: docs deploy/plugin/module-context/changelog/2026-12-08-230934-release-multiarach-build.md
- [x] T1.5 Document the cross-compile/TARGETARCH contract in the plugin context and release docs. Touches: deploy/plugin/module-context/context.md, docs/release.md
      Proof: docs deploy/plugin/module-context/context.md

## Acceptance Coverage

- AC-001 -> T1.1, T1.3
- AC-002 -> T1.2, T1.3
- AC-003 -> T1.3
- AC-004 -> T1.3, T1.5

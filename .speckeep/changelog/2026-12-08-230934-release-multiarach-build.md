### 2026-12-08 — Multi-arch image builds

- Backend and plugin build Go/UI on `$BUILDPLATFORM` and cross-compile with
  `GOARCH=$TARGETARCH`; Helm/Kustomize follow the target architecture.
- The arm64 build no longer runs target-arch stages under QEMU, so it should fit
  the release workflow timeout.

Card: release-multiarach-build

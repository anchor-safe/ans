### 2026-12-08 — Multi-arch plugin build

- The plugin cross-compiles `ans` with `GOARCH=$TARGETARCH` on the build
  platform and downloads Helm/Kustomize for the target architecture.
- The CA bundle comes from a build-platform stage, so the final image has no
  target-arch `RUN` under QEMU.

Card: release-multiarach-build

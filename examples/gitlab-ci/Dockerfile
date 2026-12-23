# Optional CI deploy image: kubectl/helm from alpine/k8s + the `ans` CLI from
# the release backend image. Pin the release tag used by your cluster.
# syntax=docker/dockerfile:1
FROM ghcr.io/anchor-safe/ans-backend:0.9.0 AS ans
FROM alpine/k8s:1.31.0
COPY --from=ans /usr/local/bin/ans /usr/local/bin/ans

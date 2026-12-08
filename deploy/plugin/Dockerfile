# syntax=docker/dockerfile:1
# CMP sidecar image: the `ans` filter plus pinned helm and kustomize.
FROM --platform=$BUILDPLATFORM golang:1.26.11 AS build
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags "-s -w" -o /out/ans ./cmd/ans

# Helm and Kustomize are fetched for the target architecture on the build host.
FROM --platform=$BUILDPLATFORM alpine:3.22 AS tools
ARG HELM_VERSION=v3.18.4
ARG KUSTOMIZE_VERSION=v5.6.0
ARG TARGETARCH
RUN apk add --no-cache ca-certificates curl \
 && TARGETARCH="${TARGETARCH:-amd64}" \
 && case "$TARGETARCH" in \
      amd64) ARCH=amd64 ;; \
      arm64) ARCH=arm64 ;; \
      *) echo "unsupported architecture: $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && mkdir -p /out \
 && curl -fsSL "https://get.helm.sh/helm-${HELM_VERSION}-linux-${ARCH}.tar.gz" \
      | tar -xz -C /tmp \
 && mv "/tmp/linux-${ARCH}/helm" /out/helm \
 && curl -fsSL "https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2F${KUSTOMIZE_VERSION}/kustomize_${KUSTOMIZE_VERSION}_linux_${ARCH}.tar.gz" \
      | tar -xz -C /out \
 && chmod +x /out/helm /out/kustomize

FROM --platform=$BUILDPLATFORM alpine:3.22 AS certs
RUN apk add --no-cache ca-certificates

FROM alpine:3.22 AS plugin
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=tools /out/helm /usr/local/bin/helm
COPY --from=tools /out/kustomize /usr/local/bin/kustomize
COPY --from=build /out/ans /usr/local/bin/ans
USER 999
ENTRYPOINT ["ans"]

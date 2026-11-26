# syntax=docker/dockerfile:1
# Two targets share one build stage:
#   docker build --target backend -t anchor-safe/ans-backend:0.1.0 .
#   docker build --target plugin  -t anchor-safe/ans-plugin:0.1.0  .
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ans ./cmd/ans \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ans-backend ./cmd/ans-backend

# Backend runtime: no helm, no kustomize, non-root, no shell dependencies.
FROM alpine:3.22 AS backend
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 ans
COPY --from=build /out/ans-backend /usr/local/bin/ans-backend
USER 65532
ENTRYPOINT ["ans-backend"]

# Plugin runtime: the CMP executes `ans generate`, which shells out to helm and
# kustomize. Versions are pinned here and recorded in versions.env.
FROM alpine:3.22 AS plugin
ARG HELM_VERSION=v3.18.4
ARG KUSTOMIZE_VERSION=v5.6.0
RUN apk add --no-cache ca-certificates curl \
 && curl -fsSL "https://get.helm.sh/helm-${HELM_VERSION}-linux-amd64.tar.gz" \
      | tar -xz -C /tmp \
 && mv /tmp/linux-amd64/helm /usr/local/bin/helm \
 && curl -fsSL "https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2F${KUSTOMIZE_VERSION}/kustomize_${KUSTOMIZE_VERSION}_linux_amd64.tar.gz" \
      | tar -xz -C /usr/local/bin \
 && rm -rf /tmp/linux-amd64
COPY --from=build /out/ans /usr/local/bin/ans
USER 999
ENTRYPOINT ["ans"]

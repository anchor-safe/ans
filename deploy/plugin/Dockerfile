# syntax=docker/dockerfile:1
# CMP sidecar image: the `ans` filter plus pinned helm and kustomize.
FROM golang:1.26.11 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ans ./cmd/ans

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

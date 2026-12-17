# syntax=docker/dockerfile:1
# Backend image: API, Raft node, FSM and the embedded web UI.

# Build the UI and Go binary on the build platform, then cross-compile for the
# target architecture so multi-arch builds do not run the toolchain under QEMU.
FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /src
COPY ui/package.json ui/package-lock.json ./
RUN npm ci --include=optional --no-audit --no-fund
COPY ui/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26.12 AS build
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/dist ./ui/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -tags ui -trimpath -ldflags "-s -w" -o /out/ans-backend ./cmd/ans-backend
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags "-s -w" -o /out/ans ./cmd/ans

# The CA bundle is architecture-independent; build it once on the host.
FROM --platform=$BUILDPLATFORM alpine:3.22 AS certs
RUN apk add --no-cache ca-certificates

FROM alpine:3.22
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/ans-backend /usr/local/bin/ans-backend
COPY --from=build /out/ans /usr/local/bin/ans
USER 65532
ENTRYPOINT ["ans-backend"]

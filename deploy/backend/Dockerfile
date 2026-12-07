# syntax=docker/dockerfile:1
# Backend image: API, Raft node, FSM and the embedded web UI.

# Build the UI first. The output is generated, not committed.
FROM node:22-alpine AS ui
WORKDIR /src
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ ./
RUN npm run build

# Backend image: API, Raft node and FSM. No helm, no kustomize.
FROM golang:1.26.11 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/dist ./ui/dist
RUN CGO_ENABLED=0 go build -tags ui -trimpath -ldflags "-s -w" -o /out/ans-backend ./cmd/ans-backend

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 ans
COPY --from=build /out/ans-backend /usr/local/bin/ans-backend
USER 65532
ENTRYPOINT ["ans-backend"]

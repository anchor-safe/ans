# syntax=docker/dockerfile:1
# Backend image: API, Raft node and FSM. No helm, no kustomize.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/ans-backend ./cmd/ans-backend

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 65532 ans
COPY --from=build /out/ans-backend /usr/local/bin/ans-backend
USER 65532
ENTRYPOINT ["ans-backend"]

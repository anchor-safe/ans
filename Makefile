GO ?= go

.PHONY: build test test-race lint vet verify dev helm-lint test-e2e-kind test-raft test-authz e2e-raft clean

build:
	$(GO) build ./...

test:
	$(GO) test ./internal/...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

lint: vet

verify: vet test-race

helm-lint:
	helm lint deploy/helm

test-e2e-kind:
	test/e2e-kind/run.sh

test-raft:
	$(GO) test -race ./internal/store/raft/... ./test/raft/...

test-authz:
	$(GO) test -race ./internal/authz/... ./internal/api/... ./internal/store/...

e2e-raft:
	test/e2e-kind/raft.sh

dev:
	mkdir -p data devkeys
	docker compose -f deploy/compose/docker-compose.yml up --build

clean:
	rm -rf bin data devkeys

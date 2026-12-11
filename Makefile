GO ?= go

.PHONY: build build-embedded test test-race lint vet verify dev dev-reset dev-raft3 raft3-down raft3-smoke audit-drill helm-lint ui ui-check ui-dev test-ui test-embedded test-e2e-kind test-e2e-kind-anchorage anchorage-backup-smoke test-raft test-authz test-scopes test-cmp test-refresh e2e-raft clean

build:
	$(GO) build ./...

build-embedded: ui
	$(GO) build -tags ui ./...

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
	bash test/helm/anchorage-render.sh
	bash test/helm/argocd-cross-namespace.sh
	bash test/helm/production-profile.sh
	bash test/helm/auth-password-render.sh

ui:
	cd ui && npm ci && npm run build

ui-check:
	cd ui && npm ci && npm run build && npm run test

ui-dev:
	cd ui && npm run dev

test-ui:
	cd ui && npm ci && npm run test

test-embedded: ui
	$(GO) test -tags ui ./ui/ ./internal/api/

test-e2e-kind:
	test/e2e-kind/run.sh

test-e2e-kind-anchorage:
	test/e2e-kind/anchorage/run.sh

anchorage-backup-smoke:
	deploy/compose/anchorage-backup-smoke.sh

test-raft:
	$(GO) test -race ./internal/store/raft/... ./test/raft/...

test-authz:
	$(GO) test -race ./internal/authz/... ./internal/api/... ./internal/store/...

test-scopes:
	$(GO) test -race ./internal/model ./internal/authz/... ./internal/api/... ./internal/client/... ./internal/resolve/... ./internal/generate ./internal/refresh ./cmd/ans

test-cmp:
	$(GO) test -race ./internal/generate ./cmd/ans

test-refresh:
	$(GO) test -race ./internal/refresh ./internal/api ./internal/config

e2e-raft:
	test/e2e-kind/raft.sh

dev:
	mkdir -p data devkeys
	docker compose -f deploy/compose/docker-compose.yml up --build

# Move a pre-0.6 (or otherwise incompatible) single-node dev store aside and
# start again on an empty schema-4 store. Keys and data/raft3 are preserved.
dev-reset:
	docker compose -f deploy/compose/docker-compose.yml down
	@stamp=$$(date +%Y%m%d%H%M%S); backup="data.bak.$$stamp"; \
	if [ -e data/store.db ] || [ -e data/raft.db ] || [ -d data/snapshots ]; then \
	  mkdir -p "$$backup"; \
	  for path in data/store.db data/raft.db data/snapshots; do \
	    if [ -e "$$path" ]; then mv "$$path" "$$backup"/; fi; \
	  done; \
	  echo "dev store moved to $$backup"; \
	else \
	  echo "no dev store to reset"; \
	fi
	mkdir -p data devkeys
	docker compose -f deploy/compose/docker-compose.yml up -d --build
	docker compose -f deploy/compose/docker-compose.yml ps

dev-raft3:
	mkdir -p data/raft3/node0 data/raft3/node1 data/raft3/node2 devkeys
	docker compose -f deploy/compose/docker-compose.raft3.yml up --build

raft3-down:
	docker compose -f deploy/compose/docker-compose.raft3.yml down

raft3-smoke:
	mkdir -p data/raft3/node0 data/raft3/node1 data/raft3/node2 devkeys
	deploy/compose/raft3-smoke.sh

audit-drill:
	test/audit/drill.sh

clean:
	rm -rf bin data devkeys

# Anchorage integration Tasks

## Phase Contract

Inputs: `spec.md`, Anchorage/Helm/cmd module contexts.
Outputs: ordered tasks with `Touches:` and observable outcomes.
Stop if: the chart would require a keyset Secret or an auto-unseal shortcut.

## Surface Map

| Surface | Tasks |
|---------|-------|
| internal/anchorage/kube.go | T1.1 |
| internal/anchorage/service.go, server.go | T1.2 |
| internal/config/config.go, cmd/ans-backend/keysource.go, main.go | T2.1 |
| cmd/ans/anchorage.go | T2.2 |
| deploy/helm/templates/, values.yaml | T3.1, T3.2, T3.3 |
| deploy/backend/Dockerfile | T4.1 |
| internal/anchorage/kube_test.go, cmd/ans-backend/keysource_test.go | T5.1, T5.2 |
| docs, module contexts, changelog | T6.1 |
| gates, evidence | T6.2 |

## Implementation Context

- MVP Slice: `anchorage.enabled=true` Helm install, Secret store, key source, `cast-off --init`.
- Acceptance Boundaries: AC-001..AC-005.
- Key Rules: no keyset in a Secret; `/keys` is a memory-backed emptyDir; one manual cast off; default chart mode unchanged.
- Data/Domain Invariants: envelope bytes are unchanged; `resourceVersion` prevents lost updates; backend writes the fetched keyset 0600; version increments on replace.
- Contracts/Protocols: `GET /v1/anchorage/keyset` with `X-Ans-Anchorage-Version`; `POST /v1/anchorage/cast-off` accepts `init`; Secret key is `keyset`.
- Proof Signals: Go tests, `helm lint`, `helm template` in both modes.
- Out of Scope: TokenReview, mTLS, automatic rotation, cloud KMS.
- DEC-001: `anchorage.enabled` defaults to `false`.
- DEC-002: in-cluster Anchorage uses the generated token Secret; no TLS in this package.
- DEC-003: rotation stays offline: export, rotate, replace, restart.
- DEC-004: the backend image includes `ans`.

## Phase 1: Secret store and bootstrap

Goal: persist the envelope in Kubernetes and allow a fresh one-command start.

- [x] T1.1 Implement `KubeStore` over the in-cluster API with create/update and `resourceVersion` retry; add the `--kube-secret` flags. Touches: internal/anchorage/kube.go, cmd/ans-backend/anchorage.go
      Proof: code internal/anchorage/kube.go KubeStore
- [x] T1.2 Add `CastOffInit`, the `init` cast-off field, the keyset version header and the CLI `--init` flag. Touches: internal/anchorage/service.go, internal/anchorage/server.go, cmd/ans/anchorage.go
      Proof: code internal/anchorage/service.go CastOffInit

## Phase 2: Backend key source

Goal: let ans-backend start without a keyset Secret.

- [x] T2.1 Add `--key-source=anchorage` with URL/token/CA, retry, 0600 key-file write and validation. Touches: internal/config/config.go, cmd/ans-backend/keysource.go, cmd/ans-backend/main.go
      Proof: code cmd/ans-backend/keysource.go fetchAnchorageKeyset
- [x] T2.2 Add `ans anchorage keyset --out` and `replace --in` for offline rotation. Touches: cmd/ans/anchorage.go
      Proof: code cmd/ans/anchorage.go newAnchorageKeysetCommand

## Phase 3: Helm

Goal: install Anchorage and wire the backend from the chart.

- [x] T3.1 Add the `anchorage` values block, helpers, token Secret, ServiceAccount/Role/RoleBinding, Service, Deployment, PDB and NetworkPolicy. Touches: deploy/helm/values.yaml, deploy/helm/templates/_helpers.tpl, deploy/helm/templates/anchorage-*.yaml
      Proof: code deploy/helm/templates/anchorage-statefulset.yaml
- [x] T3.2 Wire the backend StatefulSet: conditional copy-key, key-source args, token mount and memory-backed keys volume. Touches: deploy/helm/templates/backend-statefulset.yaml
      Proof: code deploy/helm/templates/backend-statefulset.yaml
- [x] T3.4 Support `restore.enabled` with Anchorage: add a `fetch-key` init container that downloads the keyset before `restore-data`. Touches: deploy/helm/templates/backend-statefulset.yaml, test/helm/anchorage-render.sh
      Proof: code deploy/helm/templates/backend-statefulset.yaml
- [x] T3.3 Skip the drop-anchor job and RBAC when Anchorage is enabled and keep the default path unchanged. Touches: deploy/helm/templates/drop-anchor-job.yaml, deploy/helm/templates/drop-anchor-rbac.yaml
      Proof: code deploy/helm/templates/drop-anchor-job.yaml

## Phase 4: Image

Goal: make bootstrap and rotation possible from inside the pod.

- [x] T4.1 Build and copy the `ans` client into the backend image. Touches: deploy/backend/Dockerfile
      Proof: code deploy/backend/Dockerfile

## Phase 5: Tests

Goal: prove the store, key source and chart paths.

- [x] T5.1 Cover Secret create/update/load/conflict with a fake Kubernetes API. Touches: internal/anchorage/kube_test.go
      Proof: test internal/anchorage/kube_test.go TestKubeStoreCreateThenUpdate
- [x] T5.2 Cover key fetch retry, 0600 write, bad token, invalid keyset and the cast-off init path. Touches: cmd/ans-backend/keysource_test.go, internal/anchorage/service_test.go, internal/anchorage/server_test.go, cmd/ans/anchorage_test.go
      Proof: test cmd/ans-backend/keysource_test.go TestFetchAnchorageKeysetWritesKeyFile
- [x] T5.3 Render the chart in both modes and check the Anchorage objects and backend args. Touches: test/helm/anchorage-render.sh, Makefile, .github/workflows/ci.yml
      Proof: code test/helm/anchorage-render.sh

## Phase 6: Documentation and close

Goal: document install, bootstrap, rotation and the security boundary.

- [x] T6.1 Update `docs/anchorage.md`, Helm/UI module contexts and changelogs. Touches: docs/anchorage.md, docs/runbook.md, deploy/helm/module-context/context.md, deploy/helm/module-context/changelog/, cmd/module-context/context.md, cmd/module-context/changelog/, internal/anchorage/module-context/context.md, internal/anchorage/module-context/changelog/, internal/module-context/changelog/, internal/config/module-context/changelog/, test/module-context/context.md, test/module-context/changelog/, .speckeep/changelog/
      Proof: docs docs/anchorage.md
- [x] T6.3 Write the k3s/Kubernetes quickstart with install, cast off, UI, CLI, roles, audit, Crow's Nest, rotation and cleanup. Touches: docs/quickstart.md, README.md, docs/anchorage.md
      Proof: docs docs/quickstart.md
- [x] T6.2 Run Go tests, `make verify`, `make ui-check`, `make helm-lint`, `helm template` and the render script; record evidence. Touches: .specs/active/anchorage-integration/evidence.md, .specs/active/anchorage-integration/rotation.log, .specs/active/anchorage-integration/keysource.log, .specs/active/anchorage-integration/spec.md, .specs/active/anchorage-integration/tasks.md
      Proof: manual .specs/active/anchorage-integration/evidence.md

## Phase 7: Kind end-to-end

Goal: prove the full install and rotation on a disposable cluster.

- [x] T7.1 Harden the chart for real HA: StatefulSet, headless Service, peer list, projected service-account credentials, memory headroom and render assertions. Touches: deploy/helm/templates/anchorage-statefulset.yaml, deploy/helm/templates/anchorage-service.yaml, deploy/helm/templates/_helpers.tpl, deploy/helm/values.yaml, test/helm/anchorage-render.sh
      Proof: code deploy/helm/templates/anchorage-statefulset.yaml
- [x] T7.2 Add the reload loop so a rotation written by one replica reaches the others without a restart. Touches: internal/anchorage/blob.go, internal/anchorage/service.go, internal/anchorage/service_test.go, cmd/ans-backend/anchorage.go
      Proof: code internal/anchorage/service.go Reload
- [x] T7.3 Add the kind e2e script: install, cast off, tow, value read, rotation primary check, replica and backend restart. Touches: test/e2e-kind/anchorage/run.sh
      Proof: code test/e2e-kind/anchorage/run.sh
- [x] T7.4 Add the CI job and Make target. Touches: .github/workflows/kind-e2e.yml, Makefile
      Proof: code .github/workflows/kind-e2e.yml
- [x] T7.5 Run the kind e2e and record the log. Touches: .specs/active/anchorage-integration/kind-e2e.log, .specs/active/anchorage-integration/evidence.md
      Proof: manual .specs/active/anchorage-integration/kind-e2e.log

## Acceptance Coverage

- AC-001 -> T1.1, T5.1
- AC-002 -> T2.1, T5.2
- AC-003 -> T1.2, T5.2
- AC-004 -> T3.1, T3.2, T3.3, T3.4, T5.3, T6.2
- AC-005 -> T2.2, T5.2, T6.1
- AC-006 -> T7.1, T7.2, T7.3, T7.4, T7.5
- AC-007 -> T6.3, T7.5

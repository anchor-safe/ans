#!/usr/bin/env bash
# End-to-end check: kind + Argo CD + the ans plugin sidecar.
#
# Requirements: docker, kind, kubectl, helm, go, curl.
# Required environment:
#   REPO_URL   git repository containing the demo application
#   REPO_PATH  path inside the repository (default: test/e2e-kind/demo)
# Optional: CLUSTER, ARGO_VERSION, APP_NAME, MARKER, KEEP=1
set -euo pipefail

cd "$(dirname "$0")/../.."

: "${REPO_URL:?set REPO_URL to a git repository containing test/e2e-kind/demo}"
REPO_PATH=${REPO_PATH:-test/e2e-kind/demo}
CLUSTER=${CLUSTER:-ans-e2e}
ARGO_VERSION=${ARGO_VERSION:-stable}
APP_NAME=${APP_NAME:-ans-demo}
MARKER=${MARKER:-e2e-marker-$(date +%s)}
REFRESH=${REFRESH:-0}
BACKEND_IMAGE=${BACKEND_IMAGE:-anchor-safe/ans-backend:0.7.0}
PLUGIN_IMAGE=${PLUGIN_IMAGE:-anchor-safe/ans-plugin:0.7.0}
ARGO_NS=argocd

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

for tool in docker kind kubectl helm go curl; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

cleanup() {
  if [[ "${KEEP:-0}" != "1" ]]; then
    kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

say "creating kind cluster $CLUSTER"
kind get clusters | grep -qx "$CLUSTER" || kind create cluster --name "$CLUSTER"

say "installing Argo CD ($ARGO_VERSION)"
kubectl create namespace "$ARGO_NS" --dry-run=client -o yaml | kubectl apply -f -
kubectl apply --server-side -n "$ARGO_NS" -f "https://raw.githubusercontent.com/argoproj/argo-cd/${ARGO_VERSION}/manifests/install.yaml"
kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=300s
kubectl -n "$ARGO_NS" rollout status deploy/argocd-server --timeout=300s

if [[ "$REFRESH" == "1" ]]; then
  say "creating a scoped Argo CD API token for refresh"
  ARGO_PASSWORD=$(kubectl -n "$ARGO_NS" get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d)
  kubectl -n "$ARGO_NS" patch configmap argocd-cm --type merge \
    -p '{"data":{"accounts.ans-refresh":"apiKey"}}' >/dev/null
  kubectl -n "$ARGO_NS" patch configmap argocd-rbac-cm --type merge \
    -p '{"data":{"policy.csv":"p, ans-refresh, applications, get, */*, allow\n"}}' >/dev/null
  kubectl -n "$ARGO_NS" rollout restart deploy/argocd-server >/dev/null
  kubectl -n "$ARGO_NS" rollout status deploy/argocd-server --timeout=180s >/dev/null
  kubectl -n "$ARGO_NS" port-forward svc/argocd-server 18081:443 >/dev/null 2>&1 &
  ARGO_PF=$!
  for _ in $(seq 1 60); do
    if curl -skf https://127.0.0.1:18081/healthz >/dev/null 2>&1; then break; fi
    sleep 0.5
  done
  ARGO_ADMIN_TOKEN=$(curl -sk https://127.0.0.1:18081/api/v1/session \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"admin\",\"password\":\"${ARGO_PASSWORD}\"}" \
    | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
  ARGO_TOKEN=$(curl -sk -X POST https://127.0.0.1:18081/api/v1/account/ans-refresh/token \
    -H "Authorization: Bearer ${ARGO_ADMIN_TOKEN}" \
    -H 'Content-Type: application/json' \
    -d '{"id":"ans-e2e"}' \
    | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
  SYNC_CODE=$(curl -sk -o /dev/null -w '%{http_code}' -X POST \
    -H "Authorization: Bearer ${ARGO_TOKEN}" -H 'Content-Type: application/json' \
    -d '{}' "https://127.0.0.1:18081/api/v1/applications/${APP_NAME}/sync")
  kill "$ARGO_PF" 2>/dev/null || true
  [[ -n "$ARGO_TOKEN" ]] || fail "could not obtain a scoped Argo CD API token"
  [[ "$SYNC_CODE" == "403" ]] || fail "refresh token can sync (HTTP $SYNC_CODE); it is not scoped"
  kubectl -n "$ARGO_NS" create secret generic ans-argo-refresh-token \
    --from-literal=token="$ARGO_TOKEN" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
fi

say "building and loading images"
docker build -f deploy/backend/Dockerfile -t "$BACKEND_IMAGE" .
docker build -f deploy/plugin/Dockerfile -t "$PLUGIN_IMAGE" .
kind load docker-image --name "$CLUSTER" "$BACKEND_IMAGE" "$PLUGIN_IMAGE"

say "installing the chart into $ARGO_NS"
HELM_REFRESH_ARGS=()
if [[ "$REFRESH" == "1" ]]; then
  HELM_REFRESH_ARGS=(
    --set "argocd.refresh.enabled=true"
    --set "argocd.refresh.url=https://argocd-server.${ARGO_NS}.svc"
    --set "argocd.refresh.appNamespace=${ARGO_NS}"
    --set "argocd.refresh.existingSecret=ans-argo-refresh-token"
    --set "argocd.refresh.insecureSkipTLSVerify=true"
  )
fi
helm upgrade --install ans deploy/helm -n "$ARGO_NS" \
  --set "image.repository=${BACKEND_IMAGE%:*}" \
  --set "image.tag=${BACKEND_IMAGE##*:}" \
  --set "image.pullPolicy=IfNotPresent" \
  --set "argocd.enabled=true" \
  --set "argocd.pluginImage.repository=${PLUGIN_IMAGE%:*}" \
  --set "argocd.pluginImage.tag=${PLUGIN_IMAGE##*:}" \
  --set "argocd.pluginImage.pullPolicy=IfNotPresent" \
  "${HELM_REFRESH_ARGS[@]}"

BACKEND_WORKLOAD=$(kubectl -n "$ARGO_NS" get statefulset -l app.kubernetes.io/instance=ans -o jsonpath='{.items[0].metadata.name}')
BACKEND_SVC=$(kubectl -n "$ARGO_NS" get svc -l app.kubernetes.io/instance=ans -o jsonpath='{.items[0].metadata.name}')
kubectl -n "$ARGO_NS" rollout status "statefulset/$BACKEND_WORKLOAD" --timeout=300s

say "patching the repo-server with the CMP sidecar"
PATCH_CM=$(kubectl -n "$ARGO_NS" get cm -l app.kubernetes.io/instance=ans -o name | xargs -r -n1 basename | grep repo-server-patch)
kubectl -n "$ARGO_NS" get configmap "$PATCH_CM" -o jsonpath='{.data.patch\.yaml}' \
  | kubectl -n "$ARGO_NS" patch deployment argocd-repo-server --patch-file /dev/stdin
kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=180s

kubectl -n "$ARGO_NS" get deploy argocd-repo-server \
  -o jsonpath='{range .spec.template.spec.containers[*]}{.name}{"\n"}{end}' | grep -qx ans-plugin \
  || fail "ans-plugin sidecar is missing"

say "creating a secret value and the demo application"
TOKEN_SECRET=$(kubectl -n "$ARGO_NS" get secret -l app.kubernetes.io/instance=ans -o name | sed -n 's#.*/##p' | grep -E -- '-token$' | head -n1)
[[ -n "$TOKEN_SECRET" ]] || fail "token secret is missing"
TOKEN=$(kubectl -n "$ARGO_NS" get secret "$TOKEN_SECRET" -o jsonpath='{.data.token}' | base64 -d)
[[ -n "$TOKEN" ]] || fail "token secret is empty"

go build -o /tmp/ans-e2e ./cmd/ans
kubectl -n "$ARGO_NS" port-forward "svc/$BACKEND_SVC" 18080:80 >/dev/null 2>&1 &
PF=$!
for _ in $(seq 1 60); do
  if curl -sf http://127.0.0.1:18080/readyz >/dev/null; then break; fi
  sleep 0.5
done
# A project left by a previous run is fine: the set below still rotates the value.
/tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" project create demo \
  || echo "project demo already exists (revision conflict); continuing"
/tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" env create demo dev \
  || echo "environment demo/dev already exists; continuing"
/tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" set demo/dev/main#value --value "$MARKER"
kill "$PF" 2>/dev/null || true

cat <<YAML | kubectl apply -f -
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: ${APP_NAME}
  namespace: ${ARGO_NS}
spec:
  project: default
  source:
    repoURL: ${REPO_URL}
    targetRevision: HEAD
    path: ${REPO_PATH}
    plugin:
      name: ans
  destination:
    server: https://kubernetes.default.svc
    namespace: default
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
YAML

say "waiting for the application"
for _ in $(seq 1 120); do
  STATUS=$(kubectl -n "$ARGO_NS" get application "$APP_NAME" -o jsonpath='{.status.sync.status}/{.status.health.status}' 2>/dev/null || true)
  [[ "$STATUS" == "Synced/Healthy" ]] && break
  sleep 2
done
[[ "$STATUS" == "Synced/Healthy" ]] || fail "application status is $STATUS"

GOT=$(kubectl -n default get configmap ans-demo -o jsonpath='{.data.value}')
[[ "$GOT" == "$MARKER" ]] || fail "resolved value mismatch: got '$GOT'"
say "resolved value matches"

if [[ "$REFRESH" == "1" ]]; then
  say "rotating the secret and waiting for the hard refresh"
  ROTATED="${MARKER}-rotated"
  kubectl -n "$ARGO_NS" port-forward "svc/$BACKEND_SVC" 18080:80 >/dev/null 2>&1 &
  PF=$!
  for _ in $(seq 1 60); do
    if curl -sf http://127.0.0.1:18080/readyz >/dev/null; then break; fi
    sleep 0.5
  done
  /tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" set demo/dev/main#value --value "$ROTATED"
  kill "$PF" 2>/dev/null || true

  for _ in $(seq 1 120); do
    STATUS=$(kubectl -n "$ARGO_NS" get application "$APP_NAME" -o jsonpath='{.status.sync.status}/{.status.health.status}' 2>/dev/null || true)
    GOT=$(kubectl -n default get configmap ans-demo -o jsonpath='{.data.value}' 2>/dev/null || true)
    if [[ "$STATUS" == "Synced/Healthy" && "$GOT" == "$ROTATED" ]]; then break; fi
    sleep 2
  done
  [[ "$STATUS" == "Synced/Healthy" ]] || fail "application after refresh is $STATUS"
  [[ "$GOT" == "$ROTATED" ]] || fail "value after refresh is '$GOT'"

  say "checking argo_refresh audit"
  kubectl -n "$ARGO_NS" port-forward "svc/$BACKEND_SVC" 18082:80 >/dev/null 2>&1 &
  PF=$!
  for _ in $(seq 1 60); do
    if curl -sf http://127.0.0.1:18082/readyz >/dev/null; then break; fi
    sleep 0.5
  done
  AUDIT=$(curl -sf -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:18082/v1/audit?op=argo_refresh")
  kill "$PF" 2>/dev/null || true
  [[ "$AUDIT" == *'"op":"argo_refresh"'* ]] || fail "argo_refresh audit is missing"
  [[ "$AUDIT" != *"$ROTATED"* ]] || fail "argo_refresh audit leaked the value"
  MARKER="$ROTATED"
fi

say "leak scan of repo-server and backend logs"
for selector in "deploy/argocd-repo-server" "statefulset/$BACKEND_WORKLOAD"; do
  if kubectl -n "$ARGO_NS" logs "$selector" --all-containers --tail=-1 2>/dev/null | grep -Fq "$MARKER"; then
    fail "value found in logs of $selector"
  fi
done

say "e2e passed"

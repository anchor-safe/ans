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
BACKEND_IMAGE=${BACKEND_IMAGE:-anchor-safe/ans-backend:0.1.0}
PLUGIN_IMAGE=${PLUGIN_IMAGE:-anchor-safe/ans-plugin:0.1.0}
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
kubectl apply -n "$ARGO_NS" -f "https://raw.githubusercontent.com/argoproj/argo-cd/${ARGO_VERSION}/manifests/install.yaml"
kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=300s
kubectl -n "$ARGO_NS" rollout status deploy/argocd-server --timeout=300s

say "building and loading images"
docker build -f deploy/backend/Dockerfile -t "$BACKEND_IMAGE" .
docker build -f deploy/plugin/Dockerfile -t "$PLUGIN_IMAGE" .
kind load docker-image --name "$CLUSTER" "$BACKEND_IMAGE" "$PLUGIN_IMAGE"

say "installing the chart into $ARGO_NS"
helm upgrade --install ans deploy/helm -n "$ARGO_NS" \
  --set "image.repository=${BACKEND_IMAGE%:*}" \
  --set "image.tag=${BACKEND_IMAGE##*:}" \
  --set "image.pullPolicy=IfNotPresent" \
  --set "argocd.enabled=true" \
  --set "argocd.pluginImage.repository=${PLUGIN_IMAGE%:*}" \
  --set "argocd.pluginImage.tag=${PLUGIN_IMAGE##*:}" \
  --set "argocd.pluginImage.pullPolicy=IfNotPresent"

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
TOKEN=$(kubectl -n "$ARGO_NS" get secret -l app.kubernetes.io/instance=ans -o jsonpath='{.items[0].data.token}' | base64 -d)
[[ -n "$TOKEN" ]] || fail "token secret is empty"

go build -o /tmp/ans-e2e ./cmd/ans
kubectl -n "$ARGO_NS" port-forward "svc/$BACKEND_SVC" 18080:80 >/dev/null 2>&1 &
PF=$!
for _ in $(seq 1 60); do
  if curl -sf http://127.0.0.1:18080/readyz >/dev/null; then break; fi
  sleep 0.5
done
/tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" project create demo
/tmp/ans-e2e --backend http://127.0.0.1:18080 --token "$TOKEN" set demo/main#value --value "$MARKER"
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

say "leak scan of repo-server and backend logs"
for selector in "deploy/argocd-repo-server" "statefulset/$BACKEND_WORKLOAD"; do
  if kubectl -n "$ARGO_NS" logs "$selector" --all-containers --tail=-1 2>/dev/null | grep -Fq "$MARKER"; then
    fail "value found in logs of $selector"
  fi
done

say "e2e passed"

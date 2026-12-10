#!/usr/bin/env bash
# Raft end-to-end: three nodes, failover and a plaintext leak scan.
# Requires: docker, kind, kubectl, helm, go.
# Optional: CLUSTER, NS, RELEASE, MARKER, KEEP=1
set -euo pipefail

cd "$(dirname "$0")/../.."

CLUSTER=${CLUSTER:-ans-raft-e2e}
NS=${NS:-ans-e2e}
RELEASE=${RELEASE:-ans}
BACKEND_IMAGE=${BACKEND_IMAGE:-anchor-safe/ans-backend:0.6.1}
PLUGIN_IMAGE=${PLUGIN_IMAGE:-anchor-safe/ans-plugin:0.6.1}
TOKEN=${TOKEN:-raft-e2e-token-0123456789}
MARKER=${MARKER:-raft-e2e-marker-$(date +%s)}

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

for tool in docker kind kubectl helm go; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

cleanup() {
  if [[ "${KEEP:-0}" != "1" ]]; then
    kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

pods() { kubectl -n "$NS" get pods -l app.kubernetes.io/instance="$RELEASE" -o name; }

leader() {
  local pod out id
  for pod in $(pods 2>/dev/null); do
    out=$(kubectl -n "$NS" exec "$pod" -- wget -q -O - \
      --header="Authorization: Bearer $TOKEN" http://127.0.0.1:8080/v1/cluster 2>/dev/null || true)
    id=$(printf '%s' "$out" | sed -n 's/.*"leader":"\([^"]*\)".*/\1/p')
    if [[ -n "$id" ]]; then printf '%s' "$id"; return 0; fi
  done
  return 1
}

ans_cli() {
  kubectl -n "$NS" run "ans-cli-$RANDOM" --rm -i --quiet --restart=Never \
    --image="$PLUGIN_IMAGE" --image-pull-policy=IfNotPresent \
    -- ans --backend "http://$SERVICE:80" --token "$TOKEN" "$@"
}

say "creating kind cluster $CLUSTER"
kind get clusters | grep -qx "$CLUSTER" || kind create cluster --name "$CLUSTER"

say "building and loading images"
docker build -f deploy/backend/Dockerfile -t "$BACKEND_IMAGE" .
docker build -f deploy/plugin/Dockerfile -t "$PLUGIN_IMAGE" .
kind load docker-image --name "$CLUSTER" "$BACKEND_IMAGE" "$PLUGIN_IMAGE"

say "installing the three-node chart"
helm upgrade --install "$RELEASE" deploy/helm -n "$NS" --create-namespace \
  --set "image.repository=${BACKEND_IMAGE%:*}" \
  --set "image.tag=${BACKEND_IMAGE##*:}" \
  --set "image.pullPolicy=IfNotPresent" \
  --set "token=$TOKEN"
kubectl -n "$NS" rollout status statefulset/ans-anchor-safe --timeout=300s

SERVICE=$(kubectl -n "$NS" get svc -l app.kubernetes.io/instance="$RELEASE" \
  -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | grep -v headless | head -1)
[[ -n "$SERVICE" ]] || fail "service not found"

say "waiting for a leader"
for _ in $(seq 1 60); do OLD=$(leader || true); [[ -n "$OLD" ]] && break; sleep 1; done
[[ -n "$OLD" ]] || fail "no leader was elected"
printf 'leader: %s\n' "$OLD"

say "writing through any node"
ans_cli project create demo
ans_cli env create demo dev
ans_cli set demo/dev/main#value --value "$MARKER"
GOT=$(ans_cli get demo/dev/main#value)
[[ "$GOT" == "$MARKER" ]] || fail "read before failover: got '$GOT'"
printf 'read: %s\n' "$GOT"

say "deleting the leader pod $OLD"
kubectl -n "$NS" delete pod "$OLD" --wait=false
NEW=""
for _ in $(seq 1 90); do
  CANDIDATE=$(leader || true)
  if [[ -n "$CANDIDATE" && "$CANDIDATE" != "$OLD" ]]; then NEW="$CANDIDATE"; break; fi
  sleep 1
done
[[ -n "$NEW" ]] || fail "no new leader within 90s"
printf 'new leader: %s\n' "$NEW"

say "reading after failover"
GOT=$(ans_cli get demo/dev/main#value)
[[ "$GOT" == "$MARKER" ]] || fail "read after failover: got '$GOT'"
ans_cli set demo/dev/main#value --value "${MARKER}-after"
printf 'write after failover: ok\n'

say "leak scan of data directories and logs"
for pod in $(pods); do
  if kubectl -n "$NS" exec "$pod" -- grep -rq -- "$MARKER" /data 2>/dev/null; then
    fail "plaintext found in /data of $pod"
  fi
  if kubectl -n "$NS" logs "$pod" 2>/dev/null | grep -Fq "$MARKER"; then
    fail "plaintext found in logs of $pod"
  fi
  printf '%s: ' "$pod"
  kubectl -n "$NS" exec "$pod" -- ls /data | tr '\n' ' '
  printf '\n'
done

say "raft e2e passed"

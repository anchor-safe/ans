#!/usr/bin/env bash
# Kind end-to-end: Helm install with Anchorage, cast off, key fetch, value
# round trip, peer tow, offline rotation and backend restart.
#
# Requirements: docker, kind, kubectl, helm, go, curl.
# Optional: CLUSTER, NS, RELEASE, IMAGE, KEEP=1, PASSPHRASE, TOKEN,
#           ANCHORAGE_TOKEN.
set -euo pipefail

cd "$(dirname "$0")/../../.."
ROOT=$(pwd)

CLUSTER=${CLUSTER:-ans-anchorage-e2e}
NS=${NS:-ans-e2e}
RELEASE=${RELEASE:-ans}
IMAGE=${IMAGE:-anchor-safe/ans-backend:anchorage-e2e}
KEEP=${KEEP:-0}
PASSPHRASE=${PASSPHRASE:-correct horse battery staple}
TOKEN=${TOKEN:-e2e-token-0123456789}
ANCHORAGE_TOKEN=${ANCHORAGE_TOKEN:-e2e-anchorage-token-0123456789}
MARKER=${MARKER:-anchorage-e2e-$(date +%s)}
TMP=$(mktemp -d)
PF_PID=""

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

for tool in docker kind kubectl helm go curl; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

cleanup() {
  local status=$?
  if [[ "$status" -ne 0 ]]; then
    echo "== diagnostics" >&2
    kubectl -n "$NS" get pods -o wide >&2 || true
    kubectl -n "$NS" logs statefulset/"$RELEASE"-anchor-safe-anchorage --tail=60 >&2 || true
    kubectl -n "$NS" logs statefulset/"$RELEASE"-anchor-safe --tail=60 >&2 || true
  fi
  if [[ -n "$PF_PID" ]]; then
    kill "$PF_PID" >/dev/null 2>&1 || true
  fi
  if [[ "$KEEP" != "1" ]]; then
    kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  fi
  rm -rf "$TMP"
  exit "$status"
}
trap cleanup EXIT

say "ensuring kind cluster $CLUSTER"
if ! kind get clusters | grep -qx "$CLUSTER"; then
  kind create cluster --name "$CLUSTER" --wait 120s
fi
kubectl cluster-info >/dev/null

say "ensuring a default StorageClass"
STORAGE_CLASS=${STORAGE_CLASS:-}
if [[ -z "$STORAGE_CLASS" ]]; then
  STORAGE_CLASS=$(kubectl get storageclass -o jsonpath='{.items[?(@.metadata.annotations.storageclass\.kubernetes\.io/is-default-class=="true")].metadata.name}' 2>/dev/null || true)
fi
if [[ -z "$STORAGE_CLASS" ]]; then
  kubectl apply -f https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.31/deploy/local-path-storage.yaml >/dev/null
  kubectl -n local-path-storage rollout status deployment/local-path-provisioner --timeout=120s >/dev/null
  STORAGE_CLASS=$(kubectl get storageclass -o jsonpath='{.items[0].metadata.name}')
  kubectl patch storageclass "$STORAGE_CLASS" -p '{"metadata":{"annotations":{"storageclass.kubernetes.io/is-default-class":"true"}}}' >/dev/null
fi
printf 'storage class: %s\n' "$STORAGE_CLASS"

say "building and loading $IMAGE"
docker build -f deploy/backend/Dockerfile -t "$IMAGE" .
kind load docker-image --name "$CLUSTER" "$IMAGE"

say "installing the chart with Anchorage"
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
helm upgrade --install "$RELEASE" deploy/helm -n "$NS" \
  --set "image.repository=${IMAGE%:*}" \
  --set "image.tag=${IMAGE##*:}" \
  --set "token=$TOKEN" \
  --set "anchorage.enabled=true" \
  --set "anchorage.token=$ANCHORAGE_TOKEN" \
  --set "anchorage.replicas=2" \
  --set "raft.replicas=3" \
  --set "persistence.storageClass=$STORAGE_CLASS" \
  --set "networkPolicy.enabled=false" \
  --set "backup.enabled=false" \
  --set "argocd.enabled=false" >/dev/null

say "waiting for an Anchorage pod"
POD=""
for _ in $(seq 1 120); do
  POD=$(kubectl -n "$NS" get pods -l app.kubernetes.io/component=anchorage \
    -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
  if [[ -n "$POD" ]]; then
    phase=$(kubectl -n "$NS" get pod "$POD" -o jsonpath='{.status.phase}')
    [[ "$phase" == "Running" ]] && break
  fi
  sleep 1
done
[[ -n "$POD" ]] || fail "no Anchorage pod appeared"

say "casting off $POD"
printf '%s\n' "$PASSPHRASE" | kubectl -n "$NS" exec -i "$POD" -- \
  ans --backend http://127.0.0.1:8090 --token-file /run/secrets/anchorage-token \
  anchorage cast-off --init

say "waiting for both Anchorage replicas"
kubectl -n "$NS" rollout status statefulset/"$RELEASE"-anchor-safe-anchorage --timeout=180s

say "waiting for the backend (key fetch)"
kubectl -n "$NS" rollout status statefulset/"$RELEASE"-anchor-safe --timeout=300s

say "writing and reading a value through the backend"
run_ans() {
  kubectl -n "$NS" exec "$RELEASE"-anchor-safe-0 -- \
    ans --backend http://127.0.0.1:8080 --token "$TOKEN" "$@"
}
run_ans project create smoke >/dev/null
run_ans env create smoke main >/dev/null
run_ans secret create smoke/main/main >/dev/null
run_ans set smoke/main/main#value --value "$MARKER" >/dev/null
GOT=$(run_ans get smoke/main/main#value)
[[ "$GOT" == "$MARKER" ]] || fail "read back $GOT, want $MARKER"
printf 'value round trip: ok\n'

say "building local CLI for rotation"
go build -o "$TMP/ans" ./cmd/ans
go build -o "$TMP/ans-backend" ./cmd/ans-backend

say "rotating keys through Anchorage"
kubectl -n "$NS" port-forward svc/"$RELEASE"-anchor-safe-anchorage :8090 >"$TMP/pf.log" 2>&1 &
PF_PID=$!
PORT=""
for _ in $(seq 1 60); do
  PORT=$(sed -n 's/.*127.0.0.1:\([0-9][0-9]*\) -> .*/\1/p' "$TMP/pf.log" | head -n1)
  [[ -n "$PORT" ]] && break
  sleep 0.5
done
[[ -n "$PORT" ]] || fail "port-forward did not start"
ANS_LOCAL=("$TMP/ans" --backend "http://127.0.0.1:$PORT" --token "$ANCHORAGE_TOKEN")
"${ANS_LOCAL[@]}" anchorage keyset --out "$TMP/keyset.bin" >/dev/null
ROTATE_OUT=$("$TMP/ans-backend" key rotate --key-file "$TMP/keyset.bin")
printf '%s\n' "$ROTATE_OUT"
ROTATED_PRIMARY=$(sed -n 's/.*-> \([0-9][0-9]*\).*/\1/p' <<<"$ROTATE_OUT")
[[ -n "$ROTATED_PRIMARY" ]] || fail "could not parse the rotated primary key"
"${ANS_LOCAL[@]}" anchorage replace --in "$TMP/keyset.bin" >/dev/null
sleep 6 # let the peer replicas reload the new envelope version
kill "$PF_PID" >/dev/null 2>&1 || true
PF_PID=""
kubectl -n "$NS" rollout restart statefulset/"$RELEASE"-anchor-safe >/dev/null
kubectl -n "$NS" rollout status statefulset/"$RELEASE"-anchor-safe --timeout=300s >/dev/null
GOT=$(run_ans get smoke/main/main#value)
[[ "$GOT" == "$MARKER" ]] || fail "read after rotation got $GOT"
printf 'rotation round trip: ok\n'

say "taking a restarted Anchorage replica in tow"
kubectl -n "$NS" delete pod "$RELEASE"-anchor-safe-anchorage-1 --wait=false >/dev/null
kubectl -n "$NS" rollout status statefulset/"$RELEASE"-anchor-safe-anchorage --timeout=180s
printf 'tow after restart: ok\n'

say "restarting a backend pod and reading again"
kubectl -n "$NS" delete pod "$RELEASE"-anchor-safe-0 --wait=false >/dev/null
kubectl -n "$NS" rollout status statefulset/"$RELEASE"-anchor-safe --timeout=300s >/dev/null
GOT=$(run_ans get smoke/main/main#value)
[[ "$GOT" == "$MARKER" ]] || fail "read after backend restart got $GOT"
STATUS=$(kubectl -n "$NS" exec "$RELEASE"-anchor-safe-0 -- \
  wget -q -O - --header="Authorization: Bearer $TOKEN" \
  http://127.0.0.1:8080/v1/keys/status)
[[ "$STATUS" == *"\"primary_key_id\":$ROTATED_PRIMARY"* ]] || fail "backend did not load the rotated primary key: $STATUS"
printf 'backend restart with rotated primary: ok\n'

say "anchorage kind e2e passed"

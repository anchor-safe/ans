#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

helm template ans deploy/helm -n argocd \
  --set basePath=/ans \
  --set argocd.enabled=true \
  --set argocd.pluginToken.bootstrap=true \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=ans.example.com \
  --set ingress.hosts[0].paths[0].path=/ans \
  --set ingress.hosts[0].paths[0].pathType=Prefix >"$tmp/subpath.yaml"

grep -q 'name: ANS_BASE_PATH' "$tmp/subpath.yaml"
grep -q 'value: "/ans"' "$tmp/subpath.yaml"
grep -q 'http://ans-anchor-safe.argocd.svc:80/ans' "$tmp/subpath.yaml"
grep -q 'path: "/ans"' "$tmp/subpath.yaml"
grep -q 'name: API_BASE' "$tmp/subpath.yaml"
grep -q '\${backend}\${API_BASE}/v1/me' "$tmp/subpath.yaml"
grep -q 'raft-probe-urls="http://ans-anchor-safe-0.ans-anchor-safe-headless.argocd.svc:8080/ans' "$tmp/subpath.yaml"

if grep -q 'rewrite-target' "$tmp/subpath.yaml"; then
  echo "subpath rendering added a rewrite" >&2
  exit 1
fi

echo "subpath render OK"

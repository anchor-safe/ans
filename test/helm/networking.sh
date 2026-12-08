#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

helm lint deploy/helm >/dev/null

helm template ans deploy/helm -n argocd \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.hosts[0].host=ans.example.com \
  --set ingress.hosts[0].paths[0].path=/ \
  --set ingress.hosts[0].paths[0].pathType=Prefix \
  --set ingress.tls[0].secretName=ans-tls \
  --set ingress.tls[0].hosts[0]=ans.example.com >"$tmp/ingress.yaml"

grep -q "kind: Ingress" "$tmp/ingress.yaml"
grep -q 'ingressClassName: "nginx"' "$tmp/ingress.yaml"
grep -q 'host: "ans.example.com"' "$tmp/ingress.yaml"
grep -q "name: ans-anchor-safe" "$tmp/ingress.yaml"
grep -q "number: 80" "$tmp/ingress.yaml"

helm template ans deploy/helm -n argocd \
  --set httpRoute.enabled=true \
  --set httpRoute.parentRefs[0].name=gw \
  --set httpRoute.parentRefs[0].namespace=gateway-system \
  --set httpRoute.hostnames[0]=ans.example.com >"$tmp/httproute.yaml"

grep -q "kind: HTTPRoute" "$tmp/httproute.yaml"
grep -q "name: gw" "$tmp/httproute.yaml"
grep -q "namespace: gateway-system" "$tmp/httproute.yaml"
grep -q "ans.example.com" "$tmp/httproute.yaml"
grep -q 'name: "ans-anchor-safe"' "$tmp/httproute.yaml"
grep -q "port: 80" "$tmp/httproute.yaml"

helm template ans deploy/helm -n argocd >"$tmp/off.yaml"
if grep -q "kind: Ingress\|kind: HTTPRoute" "$tmp/off.yaml"; then
  echo "exposure resources rendered while disabled" >&2
  exit 1
fi

echo "networking render OK"

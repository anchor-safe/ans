#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

helm lint deploy/helm >/dev/null

helm template ans deploy/helm -n argocd \
  --set argocd.enabled=true \
  --set argocd.pluginToken.bootstrap=true \
  --set-json 'argocd.pluginToken.bindings={"payments/dev":"viewer"}' >"$tmp/on.yaml"

grep -q "name: ans-anchor-safe-plugin-token-bootstrap" "$tmp/on.yaml"
grep -q "name: ans-anchor-safe-plugin-token-cleanup" "$tmp/on.yaml"
grep -q "name: ans-anchor-safe-plugin-token" "$tmp/on.yaml"
grep -q 'value: "ans-anchor-safe-plugin-token"' "$tmp/on.yaml"
grep -q 'helm.sh/chart: anchor-safe-0.6.0' "$tmp/on.yaml"
grep -q 'refusing to rotate' "$tmp/on.yaml"
grep -q "%{http_code}" "$tmp/on.yaml"
grep -q 'name: BACKEND' "$tmp/on.yaml"

helm template ans deploy/helm -n argocd \
  --set argocd.enabled=true \
  --set argocd.pluginToken.bootstrap=false >"$tmp/off.yaml"

if grep -q "plugin-token-bootstrap" "$tmp/off.yaml"; then
  echo "bootstrap resources rendered while disabled" >&2
  exit 1
fi

echo "plugin-token-bootstrap render OK"

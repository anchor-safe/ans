#!/usr/bin/env bash
# Proves the chart CMP config selects ans only by plugin name: no discover rule,
# and the generate command is still `ans generate`.
set -euo pipefail

cd "$(dirname "$0")/../.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

helm template ans deploy/helm -n argocd --set argocd.enabled=true >"$tmp/render.yaml"

grep -q 'name: ans-anchor-safe-cmp' "$tmp/render.yaml" || {
  echo "CMP ConfigMap is missing" >&2
  exit 1
}
grep -q 'command: \["ans", "generate"\]' "$tmp/render.yaml" || {
  echo "CMP generate command is missing" >&2
  exit 1
}

if grep -q 'discover:' "$tmp/render.yaml"; then
  echo "CMP config still configures discovery" >&2
  exit 1
fi
if grep -q 'ans\.yaml' "$tmp/render.yaml"; then
  echo "CMP config still references ans.yaml" >&2
  exit 1
fi

echo "no discovery render OK"

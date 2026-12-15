#!/usr/bin/env bash
# Render the Argo CD plugin in same-namespace, cross-namespace, existing-secret
# and fail-closed modes.
set -euo pipefail

cd "$(dirname "$0")/../.."

command -v helm >/dev/null 2>&1 || {
  echo "helm is required" >&2
  exit 1
}

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

render() {
  helm template ans deploy/helm -n ans "$@"
}

same=$(render --set argocd.enabled=true --set argocd.pluginToken.bootstrap=true)
grep -A1 -F "name: PLUGIN_NAMESPACE" <<<"$same" | grep -Fq 'value: "ans"' \
  || fail "same-namespace bootstrap does not target the release namespace"
if grep -q '^  namespace: argocd$' <<<"$same"; then
  fail "same-namespace render created a cross-namespace Role"
fi
grep -A3 -F "name: ans-anchor-safe-cmp" <<<"$same" | grep -Fq "namespace: ans" \
  || fail "same-namespace CMP ConfigMap is not in the release namespace"

cross=$(render --set argocd.enabled=true \
  --set argocd.namespace=argocd \
  --set argocd.pluginToken.bootstrap=true)
grep -A1 -F "name: PLUGIN_NAMESPACE" <<<"$cross" | grep -Fq 'value: "argocd"' \
  || fail "cross-namespace bootstrap does not target argocd"
grep -A1 -F "name: ANS_NAMESPACE" <<<"$cross" | grep -Fq 'value: "ans"' \
  || fail "cross-namespace bootstrap lost the release namespace root"
grep -Fq "namespace: argocd" <<<"$cross" || fail "no cross-namespace RBAC"
grep -Fq 'resourceNames: ["ans-anchor-safe-plugin-token"]' <<<"$cross" \
  || fail "cross-namespace Role is not limited to the plugin Secret"
grep -Fq "name: ans-anchor-safe-plugin-token" <<<"$cross" \
  || fail "patch does not reference the plugin Secret"
grep -A3 -F "name: ans-anchor-safe-cmp" <<<"$cross" | grep -Fq "namespace: argocd" \
  || fail "CMP ConfigMap is not in the Argo CD namespace"

existing=$(render --set argocd.enabled=true \
  --set argocd.namespace=argocd \
  --set argocd.pluginToken.existingSecret=my-plugin-token)
grep -Fq "name: my-plugin-token" <<<"$existing" || fail "existingSecret is not used"
if grep -q "plugin-token-bootstrap" <<<"$existing"; then
  fail "existingSecret still renders the bootstrap Job"
fi
if grep -A4 "kind: Role" <<<"$existing" | grep -q "namespace: argocd"; then
  fail "existingSecret still renders cross-namespace Role"
fi

root=$(render --set argocd.enabled=true)
grep -A4 -F "name: ANS_TOKEN" <<<"$root" | grep -Fq "name: ans-anchor-safe-token" \
  || fail "same-namespace without bootstrap does not use the root token"

if helm template ans deploy/helm -n ans \
  --set argocd.enabled=true --set argocd.namespace=argocd >/dev/null 2>&1; then
  fail "cross-namespace without a token rendered successfully"
fi
err=$(helm template ans deploy/helm -n ans \
  --set argocd.enabled=true --set argocd.namespace=argocd 2>&1 || true)
grep -Fq "cross-namespace Argo CD requires" <<<"$err" \
  || fail "cross-namespace failure message is missing"

refresh=$(render --set argocd.refresh.enabled=true \
  --set argocd.refresh.url=https://argocd.example.com \
  --set argocd.refresh.existingSecret=refresh-token)
grep -A1 -F "name: ANS_ARGOCD_REFRESH_SYNC" <<<"$refresh" | grep -Fq 'value: "true"' \
  || fail "refresh sync does not default to true"
grep -A1 -F "name: ANS_ARGOCD_REFRESH_SYNC_TIMEOUT" <<<"$refresh" | grep -Fq 'value: "5m"' \
  || fail "refresh sync timeout does not default to 5m"
refresh_off=$(render --set argocd.refresh.enabled=true \
  --set argocd.refresh.url=https://argocd.example.com \
  --set argocd.refresh.existingSecret=refresh-token \
  --set argocd.refresh.sync=false)
grep -A1 -F "name: ANS_ARGOCD_REFRESH_SYNC" <<<"$refresh_off" | grep -Fq 'value: "false"' \
  || fail "refresh sync=false is not wired"

echo "argocd cross-namespace render ok"

#!/usr/bin/env bash
# Render the documented production profile and assert its safety wiring.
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

render=$(helm template ans deploy/helm -f deploy/helm/values-production.example.yaml) ||
  fail "production profile does not render"

grep -q 'kind: PodDisruptionBudget' <<<"$render" || fail "production profile has no PDB"
grep -q 'kind: NetworkPolicy' <<<"$render" || fail "production profile has no NetworkPolicy"
grep -q 'name: ans-backup-s3' <<<"$render" || fail "production profile has no backup credentials Secret"
grep -q 'ANS_BACKUP_RETENTION_MAX_SNAPSHOTS' <<<"$render" || fail "production profile has no retention"
grep -q -- '--key-source=anchorage' <<<"$render" || fail "production profile does not use Anchorage"
grep -q 'value: "/ans"' <<<"$render" || fail "production profile lost the base path"
grep -q 'path: /readyz' <<<"$render" || fail "production profile has no readiness probe"
grep -A3 -F 'name: ans-anchor-safe-cmp' <<<"$render" | grep -q 'namespace: argocd' \
  || fail "production CMP ConfigMap is not in argocd"

echo "helm production profile ok"

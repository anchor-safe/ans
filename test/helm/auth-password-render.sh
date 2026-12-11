#!/usr/bin/env bash
# Assert the optional password-login wiring in the Helm chart.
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

default=$(helm template ans deploy/helm)
if grep -q "ANS_AUTH_PASSWORD_ENABLED" <<<"$default"; then
  fail "default render enables password login"
fi

enabled=$(helm template ans deploy/helm \
  --set auth.password.enabled=true \
  --set auth.password.sessionTTL=8h \
  --set auth.password.lockoutThreshold=4 \
  --set auth.password.lockoutWindow=10m)
grep -Fq "ANS_AUTH_PASSWORD_ENABLED" <<<"$enabled" || fail "password login flag is missing"
grep -Fq 'value: "8h"' <<<"$enabled" || fail "session ttl is missing"
grep -Fq 'value: "4"' <<<"$enabled" || fail "lockout threshold is missing"
grep -Fq 'value: "10m"' <<<"$enabled" || fail "lockout window is missing"

production=$(helm template ans deploy/helm -f deploy/helm/values-production.example.yaml)
grep -Fq "ANS_AUTH_PASSWORD_ENABLED" <<<"$production" || fail "production profile does not enable password login"

echo "helm auth password render ok"

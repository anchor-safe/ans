#!/usr/bin/env bash
# Proves the bootstrap decision: keep a valid token, rotate on 401, and refuse
# to rotate when the backend cannot validate the token.
set -euo pipefail

cd "$(dirname "$0")/../.."

command -v jq >/dev/null 2>&1 || { echo "jq is required" >&2; exit 1; }

export ANS_BOOTSTRAP_SOURCE_ONLY=1
# shellcheck disable=SC1091
. deploy/helm/files/plugin-token-bootstrap.sh

fail() { echo "FAIL: $*" >&2; exit 1; }

ANS_NAMESPACE=argocd
PLUGIN_SECRET=ans-anchor-safe-plugin-token
IDENTITY_NAME=ans-plugin
BACKEND=http://backend
API_BASE=/ans
ME_ATTEMPTS=2
ME_RETRY_DELAY=0
ME_BODY="$(mktemp)"
IDS_BODY="$(mktemp)"
STUB_INDEX="$(mktemp)"
trap 'rm -f "$ME_BODY" "$IDS_BODY" "$STUB_INDEX" "$STUB_INDEX.rc"' EXIT

kubectl() {
  case "$*" in
    *"get secret"*) printf '%s' "$(printf 'existing-token' | base64)" ;;
    *) : ;;
  esac
}

curl() {
  case "$*" in
    *"/v1/me"*)
      idx="$(cat "$STUB_INDEX" 2>/dev/null || echo 0)"
      code="$(printf '%s\n' "$STUB_CODES" | cut -d' ' -f$((idx + 1)))"
      [ -n "$code" ] || code="$(printf '%s\n' "$STUB_CODES" | awk '{print $NF}')"
      printf '%s' "$STUB_ME_BODY" >"$ME_BODY"
      printf '%s' "$code"
      echo $((idx + 1)) >"$STUB_INDEX"
      ;;
    *) return 1 ;;
  esac
}

run_case() {
  local name="$1" codes="$2" body="$3" want="$4" got
  : >"$STUB_INDEX"
  STUB_CODES="$codes"
  STUB_ME_BODY="$body"
  ( set +e; validate_existing_token; echo $? ) >"$STUB_INDEX.rc"
  got="$(cat "$STUB_INDEX.rc")"
  [ "$got" = "$want" ] || fail "$name: got $got, want $want"
  echo "ok: $name"
}

run_case "valid token is kept" "200" '{"name":"ans-plugin"}' 0
run_case "foreign identity is rotated" "200" '{"name":"someone-else"}' 1
run_case "401 is rotated" "401" '{"error":"unauthenticated"}' 1
run_case "transient failure refuses to rotate" "503 503" '' 2
run_case "transient failure recovers" "503 200" '{"name":"ans-plugin"}' 0

echo "plugin-token decisions OK"

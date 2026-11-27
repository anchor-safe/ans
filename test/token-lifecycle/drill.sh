#!/usr/bin/env bash
# Live token-lifecycle drill: create finite and perpetual tokens, wait for
# expiry, rotate a token and check the audit trail.
# Requires: go, curl, python3.
set -euo pipefail

cd "$(dirname "$0")/../.."

PORT=${PORT:-19190}
BASE="http://127.0.0.1:$PORT"
TOKEN="token-lifecycle-drill-0123456789"
DATA=$(mktemp -d)
BIN="$DATA/ans-backend"
KEY="$DATA/master.key"
PID=""

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

cleanup() {
  if [[ -n "$PID" ]]; then
    kill "$PID" >/dev/null 2>&1 || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$DATA"
}
trap cleanup EXIT

for tool in go curl python3; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

json_field() {
  python3 -c 'import json,sys; value=json.load(sys.stdin).get(sys.argv[1]); print("" if value is None else value)' "$1"
}

status() {
  curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $1" "$BASE/v1/me"
}

create_identity() {
  curl -sS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
    -d "$1" "$BASE/v1/identities"
}

rotate_identity() {
  curl -sS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
    -d '{}' "$BASE/v1/identities/$1/rotate"
}

say "building and starting a temporary backend on $BASE"
go build -o "$BIN" ./cmd/ans-backend
"$BIN" --init-key --key-file "$KEY" >/dev/null
"$BIN" --listen "127.0.0.1:$PORT" --data-dir "$DATA" --key-file "$KEY" --token "$TOKEN" \
  >"$DATA/server.log" 2>&1 &
PID=$!
for _ in $(seq 1 100); do
  if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.1
done
curl -fsS "$BASE/healthz" >/dev/null || fail "backend did not become healthy"

say "finite token expires"
FINITE=$(create_identity '{"name":"short-lived","expires_in":1}')
FINITE_ID=$(json_field id <<<"$FINITE")
FINITE_TOKEN=$(json_field token <<<"$FINITE")
[[ -n "$FINITE_ID" && -n "$FINITE_TOKEN" ]] || fail "finite token was not created"
[[ "$(status "$FINITE_TOKEN")" == "200" ]] || fail "fresh token should authenticate"
sleep 2
[[ "$(status "$FINITE_TOKEN")" == "401" ]] || fail "expired token should be rejected"
printf 'expired token: 401\n'

say "perpetual token and rotation"
PERPETUAL=$(create_identity '{"name":"legacy-service","expires_in":0}')
PERPETUAL_ID=$(json_field id <<<"$PERPETUAL")
PERPETUAL_TOKEN=$(json_field token <<<"$PERPETUAL")
[[ "$(status "$PERPETUAL_TOKEN")" == "200" ]] || fail "perpetual token should authenticate"
ROTATED=$(rotate_identity "$PERPETUAL_ID")
NEW_TOKEN=$(json_field token <<<"$ROTATED")
[[ -n "$NEW_TOKEN" && "$NEW_TOKEN" != "$PERPETUAL_TOKEN" ]] || fail "rotation did not return a new token"
[[ "$(status "$PERPETUAL_TOKEN")" == "401" ]] || fail "the old token should be invalid after rotation"
[[ "$(status "$NEW_TOKEN")" == "200" ]] || fail "the rotated token should authenticate"
printf 'old token: 401, new token: 200\n'

say "default TTL is finite"
DEFAULTED=$(create_identity '{"name":"default-ttl"}')
DEFAULT_EXPIRY=$(json_field expires_at <<<"$DEFAULTED")
[[ -n "$DEFAULT_EXPIRY" ]] || fail "a new token should have a finite default expiry"
printf 'default expires_at: %s\n' "$DEFAULT_EXPIRY"

say "audit records expiry without token material"
if ! grep -q '"op":"auth_expired"' "$DATA/server.log"; then
  fail "auth_expired audit event is missing"
fi
if grep -Fq "$FINITE_TOKEN" "$DATA/server.log"; then
  fail "server log contains the expired token"
fi
if grep -Fq "$NEW_TOKEN" "$DATA/server.log"; then
  fail "server log contains the rotated token"
fi
printf 'audit: auth_expired present, tokens absent\n'

say "token lifecycle drill passed"

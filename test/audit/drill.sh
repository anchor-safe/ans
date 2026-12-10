#!/usr/bin/env bash
# Live audit drill: write events, read/filter/paginate them, restart and read
# the retained log again. Requires: go, curl, python3.
set -euo pipefail

cd "$(dirname "$0")/../.."

PORT=${PORT:-19191}
BASE="http://127.0.0.1:$PORT"
TOKEN="audit-drill-token-0123456789"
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

start_backend() {
  "$BIN" --listen "127.0.0.1:$PORT" --data-dir "$DATA" --key-file "$KEY" --token "$TOKEN" \
    >"$DATA/server.log" 2>&1 &
  PID=$!
  for _ in $(seq 1 100); do
    if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then return 0; fi
    sleep 0.1
  done
  fail "backend did not become healthy"
}

json_field() {
  python3 -c 'import json,sys; value=json.load(sys.stdin).get(sys.argv[1]); print("" if value is None else value)' "$1"
}

say "building and starting a temporary backend on $BASE"
go build -o "$BIN" ./cmd/ans-backend
"$BIN" --init-key --key-file "$KEY" >/dev/null
start_backend

say "writing audited operations"
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"payments"}' "$BASE/v1/projects" >/dev/null
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"dev"}' "$BASE/v1/projects/payments/envs" >/dev/null
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"main"}' "$BASE/v1/projects/payments/envs/dev/secrets" >/dev/null
curl -fsS -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"value":"drill-value"}' "$BASE/v1/projects/payments/envs/dev/secrets/main/fields/password" >/dev/null
curl -fsS -H "Authorization: Bearer $TOKEN" \
  "$BASE/v1/projects/payments/envs/dev/secrets/main/fields/password" >/dev/null

VIEWER=$(curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"drill-viewer"}' "$BASE/v1/identities")
VIEWER_TOKEN=$(json_field token <<<"$VIEWER")
[[ -n "$VIEWER_TOKEN" ]] || fail "viewer token was not created"
DENIED=$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $VIEWER_TOKEN" \
  "$BASE/v1/projects/payments/envs/dev/secrets/main/fields/password")
[[ "$DENIED" == "403" ]] || fail "viewer read returned $DENIED"

say "reading, filtering and paginating the audit log"
REVEAL=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?op=reveal")
[[ "$REVEAL" == *'"op":"reveal"'* ]] || fail "reveal event is missing"
DENY=""
for _ in $(seq 1 20); do
  DENY=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?decision=deny")
  if [[ "$DENY" == *'"decision":"deny"'* ]]; then break; fi
  sleep 0.2
done
[[ "$DENY" == *'"decision":"deny"'* ]] || fail "deny event is missing"

FIRST=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?limit=1")
CURSOR=$(json_field next_cursor <<<"$FIRST")
[[ -n "$CURSOR" ]] || fail "first page has no cursor"
SECOND=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?limit=1&cursor=$CURSOR")
[[ "$SECOND" == *'"events":[{'* ]] || fail "second page is empty"
python3 - "$FIRST" "$SECOND" <<'PY'
import json, sys
first = json.loads(sys.argv[1])["events"]
second = json.loads(sys.argv[2])["events"]
if {event["id"] for event in first} & {event["id"] for event in second}:
    raise SystemExit("cursor pages duplicate an event")
PY
RETENTION=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?limit=1")
[[ "$RETENTION" == *'"max_events"'* && "$RETENTION" == *'"max_age"'* ]] || fail "retention metadata is missing"
if grep -Fq "drill-value" <<<"$REVEAL$DENY$FIRST$SECOND"; then
  fail "audit response contains the secret value"
fi
if grep -Fq "$VIEWER_TOKEN" <<<"$REVEAL$DENY$FIRST$SECOND"; then
  fail "audit response contains the viewer token"
fi
printf 'filters, cursor pages and retention: ok\n'

say "restarting the backend and reading retained events"
kill "$PID" >/dev/null 2>&1 || true
wait "$PID" 2>/dev/null || true
start_backend
PERSISTED=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$BASE/v1/audit?op=project_create")
[[ "$PERSISTED" == *'"op":"project_create"'* ]] || fail "audit log did not survive restart"
printf 'retained events after restart: ok\n'

say "audit drill passed"

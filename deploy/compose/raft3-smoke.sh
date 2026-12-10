#!/usr/bin/env bash
# Smoke drill for the local three-node Raft compose environment.
# Requires: docker with the compose plugin, curl.
# Optional: KEEP=1 (leave the cluster running), RESET=1 (delete data/raft3),
#           ANS_TOKEN, ANS_RAFT3_API_0/1/2.
set -euo pipefail

cd "$(dirname "$0")/../.."

FILE=deploy/compose/docker-compose.raft3.yml
TOKEN=${ANS_TOKEN:-dev-token-0123456789}
API_0=${ANS_RAFT3_API_0:-8080}
API_1=${ANS_RAFT3_API_1:-8081}
API_2=${ANS_RAFT3_API_2:-8082}
MARKER=${MARKER:-raft3-smoke-$(date +%s)}

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

for tool in docker curl; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

api_url() {
  case "$1" in
    node0) printf 'http://127.0.0.1:%s' "$API_0" ;;
    node1) printf 'http://127.0.0.1:%s' "$API_1" ;;
    node2) printf 'http://127.0.0.1:%s' "$API_2" ;;
    *) fail "unknown node $1" ;;
  esac
}

cluster() {
  curl -fsS -H "Authorization: Bearer $TOKEN" "$(api_url "$1")/v1/cluster"
}

leader_of() {
  sed -n 's/.*"leader":"\([^"]*\)".*/\1/p' <<<"$1"
}

voter_count() {
  local count
  count=$(grep -o '"voter":true' <<<"$1" | wc -l || true)
  printf '%s' "$count" | tr -d ' '
}

wait_cluster() {
  local want=${1:-} skip=${2:-} deadline=$((SECONDS + 90)) service body leader voters
  while (( SECONDS < deadline )); do
    for service in node0 node1 node2; do
      [[ -n "$skip" && "$service" == "$skip" ]] && continue
      body=$(cluster "$service" 2>/dev/null || true)
      leader=$(leader_of "$body")
      voters=$(voter_count "$body")
      if [[ -n "$leader" && "$voters" -eq 3 && ( -z "$want" || "$leader" != "$want" ) ]]; then
        printf '%s' "$leader"
        return 0
      fi
    done
    sleep 1
  done
  return 1
}

wait_read() {
  local service=$1 deadline=$((SECONDS + 30)) body
  while (( SECONDS < deadline )); do
    body=$(curl -fsS -H "Authorization: Bearer $TOKEN" \
      "$(api_url "$service")/v1/projects/smoke/envs/main/secrets/main/fields/value" 2>/dev/null || true)
    if [[ "$body" == *"$MARKER"* ]]; then
      return 0
    fi
    sleep 1
  done
  return 1
}

health() {
  curl -fsS -H "Authorization: Bearer $TOKEN" "$(api_url "$1")/v1/cluster/health"
}

health_true() {
  { grep -o "\"$1\":true" <<<"$2" || true; } | wc -l | tr -d ' '
}

wait_health() {
  local service=$1 want=$2 deadline=$((SECONDS + 30)) body reachable
  while (( SECONDS < deadline )); do
    body=$(health "$service" 2>/dev/null || true)
    reachable=$(health_true reachable "$body")
    if [[ "$body" == *'"quorum":true'* && "$reachable" == "$want" ]]; then
      printf '%s' "$body"
      return 0
    fi
    sleep 1
  done
  return 1
}

cleanup() {
  if [[ "${KEEP:-0}" != "1" ]]; then
    docker compose -f "$FILE" down >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

if [[ "${RESET:-0}" == "1" ]]; then
  say "resetting local data"
  docker compose -f "$FILE" down >/dev/null 2>&1 || true
  rm -rf data/raft3
fi
mkdir -p data/raft3/node0 data/raft3/node1 data/raft3/node2 devkeys

say "starting three nodes"
docker compose -f "$FILE" up -d --build

say "waiting for one leader and three voters"
LEADER=$(wait_cluster) || fail "cluster did not reach three voters within 90s"
printf 'leader: %s\n' "$LEADER"

say "writing through node0"
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"smoke"}' "$(api_url node0)/v1/projects" >/dev/null
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"main"}' "$(api_url node0)/v1/projects/smoke/envs" >/dev/null
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"main"}' "$(api_url node0)/v1/projects/smoke/envs/main/secrets" >/dev/null
curl -fsS -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"value\":\"$MARKER\"}" \
  "$(api_url node0)/v1/projects/smoke/envs/main/secrets/main/fields/value" >/dev/null
for service in node0 node1 node2; do
  wait_read "$service" || fail "node $service did not return the value"
  printf '%s: read ok\n' "$service"
done

say "checking node health"
HEALTH=$(wait_health "$LEADER" 3) || fail "health did not report three reachable nodes"
[[ "$(health_true ready "$HEALTH")" -eq 3 ]] || fail "health did not report three ready nodes"
printf 'health: 3/3 reachable and ready, quorum ok\n'

say "stopping the leader ($LEADER)"
docker compose -f "$FILE" stop "$LEADER" >/dev/null
NEW=$(wait_cluster "$LEADER" "$LEADER") || fail "no new leader within 90s"
printf 'new leader: %s\n' "$NEW"
SURVIVOR=""
for service in node0 node1 node2; do
  if [[ "$service" != "$LEADER" ]]; then SURVIVOR=$service; break; fi
done
[[ -n "$SURVIVOR" ]] || fail "no surviving node"
wait_read "$SURVIVOR" || fail "read after failover failed via $SURVIVOR"
printf 'read after failover via %s: ok\n' "$SURVIVOR"

say "checking health with the stopped leader"
HEALTH=$(wait_health "$NEW" 2) || fail "health did not report two reachable nodes after failover"
[[ "$HEALTH" == *'"reachable":false'* ]] || fail "health did not mark the stopped node unreachable"
printf 'health: 2/3 reachable, stopped node marked unreachable\n'

say "restarting $LEADER"
docker compose -f "$FILE" start "$LEADER" >/dev/null
wait_cluster >/dev/null || fail "cluster did not return to three voters"
wait_read "$LEADER" || fail "read via the restarted node failed"
printf 'read after rejoin: ok\n'

say "checking health after rejoin"
HEALTH=$(wait_health "$NEW" 3) || fail "health did not return to three reachable nodes"
printf 'health: 3/3 reachable, quorum ok\n'

say "raft3 smoke passed"

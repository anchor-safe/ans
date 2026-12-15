#!/usr/bin/env bash
# Compose drill: envelope backup + data backup + restore.
#
# MinIO and Anchorage run in Compose; the backend runs on the host so the
# script can stop it, wipe its data and restore. Test-only credentials.
set -euo pipefail

cd "$(dirname "$0")/../.."

FILE=deploy/compose/docker-compose.anchorage-backup.yml
DIR=data/anchorage-backup
TOKEN=backend-token-0123456789
ANCHORAGE_TOKEN=anchorage-token
PASS="correct horse battery staple"
S3_USER=ansbackup
S3_PASS=ansbackup-secret
KEEP=${KEEP:-0}
API=http://127.0.0.1:18080
ANCHORAGE=http://127.0.0.1:18090
BACKEND_PID=""

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

compose() { docker compose -f "$FILE" "$@"; }

mc_run() {
  compose exec -T tools sh -c \
    "export MC_CONFIG_DIR=/tmp/mc; mc alias set local http://minio:9000 '$S3_USER' '$S3_PASS' >/dev/null; $*"
}

cleanup() {
  local status=$?
  if [[ "$status" -ne 0 ]]; then
    echo "== diagnostics" >&2
    compose ps >&2 || true
    tail -40 "$DIR/backend.log" >&2 2>/dev/null || true
    compose logs --no-color anchorage --tail=40 >&2 || true
  fi
  if [[ -n "$BACKEND_PID" ]]; then
    kill "$BACKEND_PID" >/dev/null 2>&1 || true
  fi
  if [[ "$KEEP" != "1" ]]; then
    compose down -v >/dev/null 2>&1 || true
    rm -rf "$DIR"
  fi
  exit "$status"
}
trap cleanup EXIT

wait_ready() {
  local url=$1 deadline=$((SECONDS + 90))
  while (( SECONDS < deadline )); do
    if curl -fsS "$url/readyz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

start_backend() {
  local data=$1 key=$2 log=$3
  env \
    ANS_BACKUP_ENABLED=true \
    ANS_BACKUP_S3_ENDPOINT=127.0.0.1:19100 \
    ANS_BACKUP_S3_BUCKET=ans-backups \
    ANS_BACKUP_S3_REGION=us-east-1 \
    ANS_BACKUP_S3_PREFIX=drill \
    ANS_BACKUP_S3_PATH_STYLE=true \
    ANS_BACKUP_S3_SECURE=false \
    ANS_BACKUP_S3_SSE=none \
    ANS_BACKUP_S3_ACCESS_KEY="$S3_USER" \
    ANS_BACKUP_S3_SECRET_KEY="$S3_PASS" \
    "$DIR/bin/ans-backend" \
      --listen=127.0.0.1:18080 \
      --data-dir="$data" \
      --key-file="$key" \
      --key-source=anchorage \
      --anchorage-url="$ANCHORAGE" \
      --anchorage-token="$ANCHORAGE_TOKEN" \
      --token="$TOKEN" \
      --log-level=warn >"$log" 2>&1 &
  BACKEND_PID=$!
  wait_ready "$API" || fail "backend did not become ready"
}

ans_cli() {
  "$DIR/bin/ans" --backend "$API" --token "$TOKEN" "$@"
}

say "resetting the drill"
compose down -v >/dev/null 2>&1 || true
rm -rf "$DIR"
mkdir -p "$DIR"/{anchorage,out,keys,backend,restored}
chmod 777 "$DIR/anchorage" "$DIR/out"
printf '%s\n' "$PASS" > "$DIR/pass"
chmod 644 "$DIR/pass"

say "starting MinIO and Anchorage"
compose up -d --build
wait_ready "$ANCHORAGE" || fail "Anchorage did not become ready"
mc_run "mc stat local/ans-anchorage/anchorage/latest.json >/dev/null" \
  || fail "Anchorage did not upload its envelope"

say "building host CLI and backend"
mkdir -p "$DIR/bin"
go build -o "$DIR/bin/ans" ./cmd/ans
go build -o "$DIR/bin/ans-backend" ./cmd/ans-backend

say "starting the backend and writing a value"
start_backend "$DIR/backend" "$DIR/keys/runtime.key" "$DIR/backend.log"

say "checking Anchorage envelope backup admin API"
ANCH_STATUS=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$API/v1/anchorage/status")
python3 - "$ANCH_STATUS" <<'PY'
import json, sys
status = json.loads(sys.argv[1])
assert status.get("enabled") is True, status
assert status.get("backup", {}).get("enabled") is True, status
assert status["backup"].get("last_at"), status
PY
ANCH_OBJECTS=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$API/v1/anchorage/backups")
python3 - "$ANCH_OBJECTS" <<'PY'
import json, sys
objects = json.loads(sys.argv[1]).get("objects", [])
keys = {item.get("key") for item in objects}
assert "anchorage/latest.json" in keys, objects
assert all(item.get("size", 0) > 0 for item in objects), objects
PY
printf 'anchorage backup API: ok\n'

ans_cli project create smoke >/dev/null
ans_cli env create smoke dev >/dev/null
ans_cli secret create smoke/dev/main >/dev/null
ans_cli set smoke/dev/main#value --value "backup-drill-value" >/dev/null
[[ "$(ans_cli get smoke/dev/main#value)" == "backup-drill-value" ]] || fail "value round trip failed"

say "running a data backup"
curl -fsS -X POST -H "Authorization: Bearer $TOKEN" "$API/v1/backups/run" >/dev/null
OK=0
OBJECT=""
MANIFEST=""
for _ in $(seq 1 120); do
  STATUS=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$API/v1/backups/status")
  read -r OK OBJECT MANIFEST < <(python3 -c 'import json,sys; d=json.load(sys.stdin); l=d.get("last") or {}; print("1" if l.get("ok") else "0", l.get("object_key",""), l.get("manifest_key",""))' <<<"$STATUS")
  [[ "$OK" == "1" && -n "$OBJECT" && -n "$MANIFEST" ]] && break
  sleep 1
done
[[ "$OK" == "1" && -n "$OBJECT" && -n "$MANIFEST" ]] || fail "backup did not finish"
printf 'backup object: %s\nmanifest: %s\n' "$OBJECT" "$MANIFEST"

say "stopping the backend and simulating data loss"
kill "$BACKEND_PID" >/dev/null 2>&1 || true
wait "$BACKEND_PID" 2>/dev/null || true
BACKEND_PID=""
mv "$DIR/backend" "$DIR/backend.before"

say "restoring the Anchorage envelope from S3"
compose stop anchorage >/dev/null
rm -rf "$DIR/anchorage"/*
mc_run "mc cp local/ans-anchorage/anchorage/latest.json /out/anchorage-envelope.json" >/dev/null
"$DIR/bin/ans-backend" anchorage restore-envelope \
  --from "$DIR/out/anchorage-envelope.json" \
  --data-dir "$DIR/anchorage"
compose start anchorage >/dev/null
wait_ready "$ANCHORAGE" || fail "restored Anchorage did not become ready"
"$DIR/bin/ans" --backend "$ANCHORAGE" --token "$ANCHORAGE_TOKEN" \
  anchorage keyset --out "$DIR/keys/restored.key" >/dev/null
stat -c 'restored keyset: %a %n' "$DIR/keys/restored.key"

say "restoring the data snapshot"
mc_run "mc cp local/ans-backups/$OBJECT /out/backup.snapshot.json.gz" >/dev/null
mc_run "mc cp local/ans-backups/$MANIFEST /out/backup.manifest.json" >/dev/null
"$DIR/bin/ans-backend" restore \
  --from "$DIR/out/backup.snapshot.json.gz" \
  --manifest "$DIR/out/backup.manifest.json" \
  --data-dir "$DIR/restored" \
  --key-file "$DIR/keys/restored.key"

say "starting the backend on restored data"
start_backend "$DIR/restored" "$DIR/keys/runtime-restored.key" "$DIR/backend-restored.log"
GOT=$(ans_cli get smoke/dev/main#value)
[[ "$GOT" == "backup-drill-value" ]] || fail "restored value = $GOT"
printf 'restored value: ok\n'

say "anchorage backup/restore drill passed"

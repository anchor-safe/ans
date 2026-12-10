#!/usr/bin/env bash
# Seed demo secrets and render examples/cli/manifest.yaml through `ans resolve`.
#
# Requires the docker compose backend on 127.0.0.1:8080 (make dev) or any
# backend; override ANS_BACKEND/ANS_TOKEN. The values below are fake and the
# resolved output intentionally prints them: this is a substitution demo, not
# a place for real secrets.
set -euo pipefail

cd "$(dirname "$0")/../.."

export ANS_BACKEND="${ANS_BACKEND:-http://127.0.0.1:8080}"
export ANS_TOKEN="${ANS_TOKEN:-dev-token-0123456789}"
ANS_BIN="${ANS_BIN:-./bin/ans}"

if [[ ! -x "$ANS_BIN" ]]; then
  go build -o "$ANS_BIN" ./cmd/ans
fi

# Creating an existing project, environment or secret is fine on a rerun.
"$ANS_BIN" project create payments >/dev/null 2>&1 || true
"$ANS_BIN" env create payments dev >/dev/null 2>&1 || true
"$ANS_BIN" secret create payments/dev/database >/dev/null 2>&1 || true
"$ANS_BIN" secret create payments/dev/config >/dev/null 2>&1 || true

set_field() {
  "$ANS_BIN" set "payments/dev/$1#$2" --value "$3" >/dev/null
  printf 'seeded payments/dev/%s#%s\n' "$1" "$2"
}

set_field database host 'db.internal'
set_field database user 'app'
set_field database password 'p@ss w0rd/42'
set_field database dsn 'postgres://app:p@ss w0rd/42@db:5432/app'
set_field database token 'tok_live_demo'
set_field config bundle '{"db":{"host":"db.internal","port":5432}}'
set_field config list 'alpha;beta;gamma'

printf '\nresolved manifest:\n\n'
exec "$ANS_BIN" resolve < examples/cli/manifest.yaml

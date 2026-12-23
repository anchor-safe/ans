#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d /tmp/opencode/ans-compose-smoke.XXXXXX)
project="ans-smoke-$(date +%s)-$$"
port=18080
cleanup() {
  docker compose -f "$work/docker-compose.yml" -p "$project" down --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

mkdir -p "$work/data" "$work/devkeys"
python3 - "$repo_root/deploy/compose/docker-compose.yml" "$work/docker-compose.yml" "$repo_root" "$work" "$port" <<'PY'
import sys
src, dst, root, work, port = sys.argv[1:]
text = open(src).read()
text = text.replace('../../devkeys', work + '/devkeys')
text = text.replace('../../data', work + '/data')
text = text.replace('../..', root)
text = text.replace('"8080:8080"', f'"{port}:8080"').replace('"8300:8300"', '"18300:8300"')
open(dst, 'w').write(text)
PY

export ANS_BACKEND_IMAGE="${ANS_SMOKE_IMAGE:-anchor-safe/ans-backend:smoke-$$}"
export ANS_UID="$(id -u)"
export ANS_GID="$(id -g)"
if [[ "${ANS_SMOKE_SKIP_BUILD:-0}" == "1" ]]; then
  docker compose -f "$work/docker-compose.yml" -p "$project" up -d --no-build backend
else
  docker compose -f "$work/docker-compose.yml" -p "$project" up -d --build backend
fi

python3 - "$port" <<'PY'
import base64, json, sys, time, urllib.error, urllib.request
port = int(sys.argv[1])
base = f"http://127.0.0.1:{port}"
token = "dev-token-0123456789"

def request(method, path, body=None, expect=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            status = resp.status
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        status = exc.code
        raw = exc.read().decode()
    if expect is not None and status != expect:
        raise AssertionError(f"{method} {path}: status {status}, want {expect}: {raw}")
    return status, raw

# Wait for readiness.
deadline = time.time() + 120
while True:
    try:
        with urllib.request.urlopen(base + "/readyz", timeout=2) as resp:
            if resp.status == 200:
                break
    except Exception:
        pass
    if time.time() > deadline:
        raise SystemExit("backend did not become ready")
    time.sleep(1)

# Embedded UI assets are served.
with urllib.request.urlopen(base + "/", timeout=5) as resp:
    html = resp.read().decode()
    assert resp.status == 200 and "Anchor Safe" in html, "UI shell missing"

# 1. Legacy 0.8 create/read/resolve payloads remain compatible.
request("POST", "/v1/projects", {"name": "legacy"}, 201)
_, raw = request("POST", "/v1/projects/legacy/envs", {"name": "dev"}, 201)
assert json.loads(raw)["display_name"] == "dev"
request("POST", "/v1/projects/legacy/envs/dev/secrets", {"name": "main", "fields": {"a": "one"}}, 201)
_, raw = request("GET", "/v1/projects/legacy/envs/dev/secrets/main", expect=200)
assert json.loads(raw)["fields"]["a"] == "one"
_, raw = request("POST", "/v1/resolve", {"refs": [{"project": "legacy", "env": "dev", "secret": "main", "field": "a"}]}, 200)
assert json.loads(raw)["values"]["legacy/dev/main#a"] == "one"

# 2. New entity create with display name + metadata and conflict suggestions.
_, raw = request("POST", "/v1/projects", {"slug": "payments", "display_name": "Платежи 🚀", "description": "Money", "owner": "team", "tags": ["prod"]}, 201)
assert json.loads(raw)["slug"] == "payments" and json.loads(raw)["display_name"] == "Платежи 🚀"
_, raw = request("POST", "/v1/projects", {"slug": "payments", "display_name": "Duplicate"}, 409)
assert '"suggested_slug":"payments-2"' in raw, raw
_, raw = request("POST", "/v1/projects/payments/envs", {"slug": "prod", "display_name": "Production"}, 201)
assert json.loads(raw)["slug"] == "prod"
_, raw = request("POST", "/v1/projects/payments/envs", {"slug": "prod"}, 409)
assert '"suggested_slug":"prod-2"' in raw, raw
_, raw = request("POST", "/v1/projects/payments/envs/prod/secrets", {
    "slug": "database", "display_name": "База данных", "description": "Primary DB",
    "owner": "dba", "tags": ["postgres"], "fields": {"password": "s3cr3t-value"},
}, 201)
assert json.loads(raw)["display_name"] == "База данных"
_, raw = request("POST", "/v1/projects/payments/envs/prod/secrets", {"slug": "database"}, 409)
assert '"suggested_slug":"database-2"' in raw, raw

# 3. Metadata PATCH persists without values and is visible in list/detail.
_, raw = request("PATCH", "/v1/projects/payments/envs/prod/secrets/database", {
    "description": "Updated DB", "owner": "sre", "tags": ["pg", "eu"],
}, 200)
assert "s3cr3t-value" not in raw
_, raw = request("GET", "/v1/projects/payments", expect=200)
assert '"display_name":"Платежи 🚀"' in raw and '"display_name":"База данных"' in raw and '"owner":"sre"' in raw, raw
_, raw = request("GET", "/v1/projects/payments/envs/prod/secrets/database", expect=200)
secret = json.loads(raw)
assert secret["display_name"] == "База данных" and secret["description"] == "Updated DB"
assert secret["owner"] == "sre" and secret["fields"]["password"] == "s3cr3t-value"

# 4. Field update preserves metadata; copy inherits metadata.
request("PUT", "/v1/projects/payments/envs/prod/secrets/database/fields/host", {"value": "db.internal"}, 200)
_, raw = request("GET", "/v1/projects/payments/envs/prod/secrets/database", expect=200)
secret = json.loads(raw)
assert secret["description"] == "Updated DB" and secret["owner"] == "sre", secret
request("POST", "/v1/projects/payments/envs/prod/secrets/database/copy", {"target_env": "prod", "target_secret": "database-copy"}, 201)
_, raw = request("GET", "/v1/projects/payments/envs/prod/secrets/database-copy", expect=200)
copied = json.loads(raw)
assert copied["description"] == "Updated DB" and copied["owner"] == "sre" and copied["fields"]["password"] == "s3cr3t-value"

# 5. Audit contains metadata operation and no values.
_, raw = request("GET", "/v1/audit?op=secret_metadata", expect=200)
assert '"op":"secret_metadata"' in raw and "s3cr3t-value" not in raw
print("compose smoke ok")
PY

#!/usr/bin/env bash
# Render both Helm modes and assert the Anchorage wiring.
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
grep -q "key-src" <<<"$default" || fail "default render has no key-src volume"
grep -q "copy-key" <<<"$default" || fail "default render has no copy-key init container"
if grep -q -- "--key-source=anchorage" <<<"$default"; then
  fail "default render unexpectedly enables anchorage"
fi

anchorage=$(helm template ans deploy/helm \
  --set anchorage.enabled=true \
  --set networkPolicy.enabled=true \
  --set pdb.enabled=true)

for needle in \
  "kind: StatefulSet" \
  "name: ans-anchor-safe-anchorage" \
  "name: ans-anchor-safe-anchorage-headless" \
  "kind: PodDisruptionBudget" \
  "kind: NetworkPolicy" \
  "name: ans-anchor-safe-anchorage-token" \
  "name: ans-anchor-safe-anchorage" \
  "kind: Role" \
  "kind: RoleBinding"; do
  grep -Fq "$needle" <<<"$anchorage" || fail "missing $needle"
done

grep -Fq -- "--key-source=anchorage" <<<"$anchorage" || fail "backend has no key source"
grep -Fq -- "--anchorage-url=http://ans-anchor-safe-anchorage:8090" <<<"$anchorage" || fail "backend has no anchorage URL"
grep -Fq -- "--anchorage-token-file=/run/secrets/anchorage-token" <<<"$anchorage" || fail "backend has no token mount"
grep -Fq "medium: Memory" <<<"$anchorage" || fail "keys volume is not memory-backed"
grep -Fq -- '--peers="http://ans-anchor-safe-anchorage-0.ans-anchor-safe-anchorage-headless' <<<"$anchorage" || fail "anchorage replicas have no peers"

backup=$(helm template ans deploy/helm \
  --set anchorage.enabled=true \
  --set anchorage.backup.enabled=true \
  --set anchorage.backup.s3.endpoint=minio:9000 \
  --set anchorage.backup.s3.bucket=ans-anchorage \
  --set anchorage.backup.s3.existingSecret=backup-creds)
grep -Fq "ANS_ANCHORAGE_BACKUP_S3_ENDPOINT" <<<"$backup" || fail "backup endpoint is missing"
grep -Fq "ANS_ANCHORAGE_BACKUP_S3_BUCKET" <<<"$backup" || fail "backup bucket is missing"
grep -Fq "ANS_ANCHORAGE_BACKUP_S3_ACCESS_KEY" <<<"$backup" || fail "backup credentials are missing"
if helm template ans deploy/helm --set anchorage.enabled=true --set anchorage.backup.enabled=true \
  --set anchorage.backup.s3.endpoint=minio:9000 --set anchorage.backup.s3.bucket=ans-anchorage >/dev/null 2>&1; then
  fail "backup enabled without a credentials Secret rendered"
fi

restore=$(helm template ans deploy/helm \
  --set anchorage.enabled=true \
  --set restore.enabled=true \
  --set backup.s3.existingSecret=creds \
  --set backup.s3.bucket=bucket \
  --set backup.s3.endpoint=s3.example.com \
  --set restore.objectKey=snap.snapshot.json.gz)
grep -Fq "name: fetch-key" <<<"$restore" || fail "restore has no fetch-key init container"
grep -Fq "anchorage keyset --out /keys/master.key" <<<"$restore" || fail "restore does not fetch the keyset"
grep -Fq "name: restore-data" <<<"$restore" || fail "restore-data init container is missing"

if grep -q "key-src" <<<"$anchorage"; then
  fail "anchorage mode still mounts the key Secret"
fi
if grep -q "copy-key" <<<"$anchorage"; then
  fail "anchorage mode still has the copy-key init container"
fi
if grep -q "ans-anchor-safe-drop-anchor" <<<"$anchorage"; then
  fail "anchorage mode still renders the drop-anchor resources"
fi


scheduled=$(helm template ans deploy/helm \
  --set-string 'raft.nodeSelector.data-locality-important=1')
grep -Fq "nodeSelector:" <<<"$scheduled" || fail "raft nodeSelector is missing"
grep -Fq 'data-locality-important: "1"' <<<"$scheduled" || fail "raft nodeSelector value is missing"

echo "helm anchorage render ok"

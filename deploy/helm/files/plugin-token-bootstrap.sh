#!/bin/sh
# Bootstrap or refresh the scoped plugin identity token.
#
# A transient backend failure must never rotate a token that the running
# repo-server sidecar still uses: that would break every render until the
# sidecar is restarted. Rotate only on a definite 401 (or when the token is
# missing), and fail the Job on an inconclusive response.
set -eu

PLUGIN_NAMESPACE="${PLUGIN_NAMESPACE:-$ANS_NAMESPACE}"

ME_BODY="${ME_BODY:-/tmp/ans-plugin-me.json}"
IDS_BODY="${IDS_BODY:-/tmp/ans-plugin-identities.json}"
ME_ATTEMPTS="${ME_ATTEMPTS:-20}"
ME_RETRY_DELAY="${ME_RETRY_DELAY:-3}"

wait_for_backend() {
  i=1
  while [ "$i" -le 120 ]; do
    if curl -sf "${BACKEND}/readyz" >/dev/null 2>&1; then
      return 0
    fi
    i=$((i + 1))
    sleep 2
  done
  echo "backend did not become ready"
  return 1
}

# 0 = keep the token, 1 = rotate it, 2 = cannot validate it right now.
validate_existing_token() {
  existing="$(kubectl -n "$PLUGIN_NAMESPACE" get secret "$PLUGIN_SECRET" -o jsonpath='{.data.token}' 2>/dev/null | base64 -d 2>/dev/null || true)"
  [ -n "$existing" ] || return 2
  attempt=1
  while :; do
    code="$(curl -s -o "$ME_BODY" -w '%{http_code}' -H "Authorization: Bearer ${existing}" "${BACKEND}${API_BASE}/v1/me" 2>/dev/null || true)"
    case "$code" in
      200)
        if [ "$(jq -r '.name // empty' "$ME_BODY" 2>/dev/null)" = "$IDENTITY_NAME" ]; then
          return 0
        fi
        return 1
        ;;
      401)
        return 1
        ;;
    esac
    if [ "$attempt" -ge "$ME_ATTEMPTS" ]; then
      return 2
    fi
    attempt=$((attempt + 1))
    sleep "$ME_RETRY_DELAY"
  done
}

# Prints the identity ID, or returns 2 when the list itself is unavailable.
identity_id() {
  code="$(curl -s -o "$IDS_BODY" -w '%{http_code}' -H "Authorization: Bearer ${root_token}" "${BACKEND}${API_BASE}/v1/identities" 2>/dev/null || true)"
  [ "$code" = "200" ] || return 2
  jq -r --arg name "$IDENTITY_NAME" '.identities[]? | select(.name == $name) | .id' "$IDS_BODY" | head -n1
}

rotate_or_create() {
  identities="$(curl -sf -H "Authorization: Bearer ${root_token}" "${BACKEND}${API_BASE}/v1/identities")"
  id="$(printf '%s' "$identities" | jq -r --arg name "$IDENTITY_NAME" '.identities[]? | select(.name == $name) | .id' | head -n1)"
  if [ -n "$id" ]; then
    response="$(curl -sf -X POST -H "Authorization: Bearer ${root_token}" -H 'Content-Type: application/json' -d '{"expires_in":0}' "${BACKEND}${API_BASE}/v1/identities/${id}/rotate")"
  else
    response="$(curl -sf -X POST -H "Authorization: Bearer ${root_token}" -H 'Content-Type: application/json' -d "$body" "${BACKEND}${API_BASE}/v1/identities")"
  fi
  token="$(printf '%s' "$response" | jq -r '.token // empty')"
  [ -n "$token" ] || { echo "identity response has no token"; return 1; }
  kubectl -n "$PLUGIN_NAMESPACE" create secret generic "$PLUGIN_SECRET" --from-literal=token="$token" --dry-run=client -o yaml | kubectl -n "$PLUGIN_NAMESPACE" apply -f -
  echo "plugin token bootstrapped"
}

main() {
  wait_for_backend
  root_token="$(kubectl -n "$ANS_NAMESPACE" get secret "$ROOT_SECRET" -o jsonpath='{.data.token}' | base64 -d)"
  [ -n "$root_token" ] || { echo "root token is missing"; return 1; }
  body="$(jq -n --arg name "$IDENTITY_NAME" --argjson defaultViewer "$DEFAULT_VIEWER" --argjson canRegister "$CAN_REGISTER_APPS" --argjson bindings "$BINDINGS" '{name:$name,admin:false,default_viewer:$defaultViewer,can_register_apps:$canRegister,bindings:$bindings,expires_in:0}')"

  if [ "$ROTATE_ON_UPGRADE" != "true" ] && kubectl -n "$PLUGIN_NAMESPACE" get secret "$PLUGIN_SECRET" >/dev/null 2>&1; then
    if validate_existing_token; then
      if id="$(identity_id)"; then
        if [ -n "$id" ]; then
          curl -sf -X PUT -H "Authorization: Bearer ${root_token}" -H 'Content-Type: application/json' -d "$body" "${BACKEND}${API_BASE}/v1/identities/${id}" >/dev/null
        fi
        echo "plugin identity is current"
        return 0
      fi
      echo "cannot list identities; keeping the current plugin token" >&2
      return 1
    else
      status=$?
      if [ "$status" -eq 2 ]; then
        echo "cannot validate the plugin token; refusing to rotate a token the sidecar may still use" >&2
        return 1
      fi
    fi
  fi
  rotate_or_create
}

if [ "${ANS_BOOTSTRAP_SOURCE_ONLY:-}" != "1" ]; then
  main "$@"
fi

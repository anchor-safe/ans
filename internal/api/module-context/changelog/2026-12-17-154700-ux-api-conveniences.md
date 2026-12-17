### 2026-12-17 — Generic usage, check and copy endpoints

- Added `POST /v1/usages` and `GET .../secrets/{secret}/refs` with kind/name/location/owner/registered_by, secret-scoped ref filtering and legacy Argo compatibility.
- Added value-free `POST /v1/check` reusing resolve validation/authorization/read with `check` audit.
- Added atomic same-project `POST .../secrets/{secret}/copy` with overwrite/conflict rules, source scope audit and target refresh.

Card: ux-api-conveniences

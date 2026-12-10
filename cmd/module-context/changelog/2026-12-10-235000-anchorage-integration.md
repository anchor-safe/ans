### 2026-12-10 — Anchorage commands and key source

- Added `--key-source=anchorage` with retry, token/CA flags and a 0600 key-file write; the backend waits for Anchorage instead of reading a keyset Secret.
- Added `ans anchorage keyset --out` and `replace --in` for offline rotation, plus `cast-off --init` for the one-step bootstrap.
- The backend image now carries the `ans` client so bootstrap and rotation work from one `kubectl exec`.

Card: anchorage-integration

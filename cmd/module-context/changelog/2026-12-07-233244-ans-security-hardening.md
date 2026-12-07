### 2026-12-07 — Key startup fails fast

- Normal `ans-backend` startup loads the existing key and exits non-zero when it
  is missing or unreadable; only `--init-key` creates a key.
- `ans token create` gained `--can-register-apps` for the Argo plugin identity.
- Card: ans-security-hardening

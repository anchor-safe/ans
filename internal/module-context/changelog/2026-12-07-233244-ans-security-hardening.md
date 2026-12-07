### 2026-12-07 — Security hardening baseline

- Identity gained the additive `can_register_apps` capability; viewer/editor
  bindings do not imply refresh registration.
- `crypto.Load` remains non-generating; normal startup now uses it and fails fast.
- Go toolchain moved to 1.26.11; `govulncheck` reports zero reachable stdlib
  vulnerabilities and `staticcheck` is clean.
- Card: ans-security-hardening

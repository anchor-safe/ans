### 2026-12-07 — Identity capability in the typed client

- `CreateIdentityWithCapabilities` sends the additive `can_register_apps` field;
  `CreateIdentity` keeps its signature and defaults the capability to false.
- `client.Identity` exposes `can_register_apps` in listings and responses.
- Card: ans-security-hardening

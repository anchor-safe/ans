### 2026-12-07 — AppRef validation for safe keys

- `AppRef.Validate` rejects C0/DEL control characters and caps namespace, name,
  project, source repo/path and revision lengths.
- `AppRefKey` stays collision-safe because NUL separators cannot appear in the
  validated components.
- Card: ans-security-hardening

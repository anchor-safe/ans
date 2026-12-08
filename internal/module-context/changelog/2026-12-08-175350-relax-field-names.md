### 2026-12-08 — Mixed-case field names

- Split the field pattern from the secret pattern; `ValidField` now accepts
  `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`.
- `ValidProject` and `ValidSecret` remain lowercase.

Card: relax-field-names

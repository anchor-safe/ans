### 2026-12-08 — Create secret with fields

- `POST /v1/projects/{p}/secrets` accepts optional `fields`, validates names and
  values, and stores them with the new secret at revision 1 in one write.
- `secret_create` audits the field names only; `{name}` alone still creates an
  empty secret.
- Rejected fields leave the project revision and secret list untouched.

Card: secret-create-fields

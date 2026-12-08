### 2026-12-08 — Create secret with fields

- The New secret dialog now collects the name and fields through the shared
  `SecretFieldsEditor`.
- Create sends one POST with `{name, fields}` and opens the populated secret at
  revision 1; no follow-up `PUT` bumps it to 2.
- The shared editor validates field names against the API pattern before
  sending, so `appType` or a leading separator is rejected inline.
- Empty fields still create an empty secret, and update/removal behaviour is
  unchanged.

Card: secret-create-fields

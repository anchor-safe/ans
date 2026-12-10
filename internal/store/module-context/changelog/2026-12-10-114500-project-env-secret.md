### 2026-12-10 — Project → environment → secret hierarchy

- `ReferenceStore` is env-aware: `AppsForField`, `AppsForSecret`, `AppsForEnv` and env ref keys.
- Canonical application refs are `project/env/secret#field`; the store still owns only ciphertext.

Card: project-env-secret

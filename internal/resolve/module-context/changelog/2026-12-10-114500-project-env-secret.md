### 2026-12-10 — Project → environment → secret hierarchy

- Parser accepts `project/env/secret#field` and rejects the two-segment form.
- Short `secret#field` tokens require both project and environment annotations.
- Ref keys and batch output include the environment.

Card: project-env-secret

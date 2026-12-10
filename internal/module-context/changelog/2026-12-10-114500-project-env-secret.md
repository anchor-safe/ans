### 2026-12-10 — Project → environment → secret hierarchy

- Model, crypto, backup and restore moved to schema 4: environments live in the encrypted index, and the environment is part of the secret AAD.
- Schema 3 store, snapshot and backup documents are rejected; there is no migration path.
- Backup/restore keeps one keyset and one backup for every environment.

Card: project-env-secret

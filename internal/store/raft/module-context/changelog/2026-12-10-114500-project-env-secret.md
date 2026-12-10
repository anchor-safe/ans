### 2026-12-10 — Project → environment → secret hierarchy

- FSM snapshots and commands carry schema 4 indexes and env-scoped secret records.
- Snapshot restore rejects schema 1–3 and keeps env metadata in the replicated project index.

Card: project-env-secret

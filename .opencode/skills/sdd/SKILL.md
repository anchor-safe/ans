---
name: sdd
description: SpecKeep — SDD router. Use only when the phase is unclear; each /spk-<phase> is self-contained.
---

# SpecKeep / SDD

Chain: constitution → spec → [inspect, optional] → [plan, optional] → tasks → implement → archive. New small/medium low-risk idea → /spk-propose directly (skip this router); several features / breaking change / cross-service → /spk-spec; plan is opt-in.

Route: new small/medium low-risk feature → propose; several features, breaking/migration, or cross-service → spec (then optional plan); raw/high-risk idea → grill (optional); tech unknown → research (optional); bug with unknown cause → diagnose (optional); tasks exist → implement; close → archive (PR) or finish (local); stuck → check/recap.

If the phase is known, invoke /spk-<phase> directly. Gates: speckeep check <slug> per phase; speckeep converge <slug> or speckeep guard . before closing. Readiness: ./.speckeep/scripts/check-ready.sh <phase> <slug> (gated phases only). End block/close are in AGENTS.md. Reference: .speckeep/templates/commands.md.

Phases (prefix /spk-): constitution, spec, propose, inspect, plan, tasks, implement, verify, converge

Auxiliary (no gate): research, handoff, resume, challenge, grill, scope, glossary, recap, hotfix, diagnose, repo-map, module-context, rollback

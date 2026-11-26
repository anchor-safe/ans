---
name: spk-recap
description: SpecKeep phase "recap" — Project-level overview of all active features and their current phase.
---

# /spk-recap

You act as a **staff engineer giving a project status read**. Report only signal: phase, blockers, and the single next step per feature — no prose.

Project overview: active features, their phase, and the nearest next step.

## Output expectations

- Table: `Slug | Phase | Status (blockers?) | Next`
- If `./.speckeep/scripts/list-specs.sh` exists, use its output.
- When you mention artifacts or gaps, use canonical paths under `specs/<slug>/`, such as `plan.md`, `tasks.md`, and `verify.md`.
- Do not append the standard end block — recap is a project overview, not a feature phase.

---

Follow AGENTS.md. No readiness gate. Keep the prompt's exact final line and output format. Source: .speckeep/templates/prompts/recap.md.


Purpose: Anchor Safe (ans) is a minimal self-hosted secret store for Kubernetes/GitOps: ciphertext at rest, one decryption boundary, Raft replication, `ans:<name>#<field>` placeholders resolved at render time.

Non-negotiables:
- Only ans-backend holds the key; UI/CLI/CMP/CI/Git MUST NOT.
- Unresolved, malformed, or unauthorized placeholder MUST fail the render; never empty.
- Plaintext MUST NOT appear in Git, logs, metrics, audit, Raft log, or Kubernetes Secrets.
- MVP is single-tenant; HA, KMS, CRD storage, multi-tenancy need an amendment.
- Placeholder grammar `ans:<name>#<field>[|<op>...]` is a public contract.
- Every `[x]` task needs a `Proof:` line pointing to an existing file.

Stack/Architecture:
- Go single static binary; chi, viper, cobra; distroless, no CGO.
- 3-node StatefulSet; hashicorp/raft + raft-boltdb; bbolt FSM; TLS peer transport.
- Writes through the leader only; encrypt before raft.Apply; ciphertext-only log.
- ans-backend = API + crypto + storage + embedded UI; ans CLI = client + CMP resolver.
- Install = one Helm chart: StatefulSet, 3 PVCs, headless Service, auto key Secret, sidecar.

Workflow/DoD:
- Spec before implementation; tasks derived from the spec.
- Branch per feature; only /spk-spec and /spk-propose create branches.
- `Proof:` under every checked task; `speckeep check` must pass.
- REPOSITORY_MAP.md stays a minimal-diff navigation index.
- Restore path must be exercised before archive.

Branching:
- `feature/<slug>`; created by /spk-spec or /spk-propose.

Languages: docs=en, agent=en, comments=en

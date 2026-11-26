Purpose: Anchor Safe (ans) is a minimal self-hosted secret store for Kubernetes/GitOps: ciphertext at rest, one decryption boundary, Raft replication, `ans:<name>#<field>` placeholders resolved at render time.

Non-negotiables:
- Only ans-backend holds the key; clients and Git never do.
- Every value operation authorizes the caller; deny by default; tokens are stored as hashes; the root token is config-only.
- Unresolved or unauthorized placeholders fail the render; never empty.
- Plaintext never appears in Git, logs, audit, Raft logs, or Kubernetes Secrets.
- Single tenant with scoped identities and per-project viewer/editor roles; KMS, CRD storage and per-field ACL need an amendment.
- The placeholder grammar is a public contract.
- Every `[x]` task has a `Proof:` line.

Stack/Architecture:
- Go single binary; chi, viper, cobra; distroless, no CGO.
- 3-node StatefulSet; hashicorp/raft + raft-boltdb; bbolt FSM; TLS peers.
- Writes only through the leader; encrypt before apply; ciphertext-only log.
- ans-backend = API + crypto + storage + embedded UI; ans CLI = client + CMP resolver.
- One Helm chart: StatefulSet, 3 PVCs, headless Service, key volume, sidecar.

Workflow/DoD:
- Spec before implementation; tasks derived from it.
- Branch per feature; only /spk-spec and /spk-propose create branches.
- `Proof:` under every checked task; `speckeep check` must pass.
- REPOSITORY_MAP.md stays a minimal-diff index.
- Restore is exercised before archive.

Branching: `feature/<slug>`, created by /spk-spec or /spk-propose.

Languages: docs=en, agent=en, comments=en

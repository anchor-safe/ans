Purpose: Anchor Safe (ans) is a minimal self-hosted secret store for Kubernetes/GitOps: ciphertext at rest, one decryption boundary, Raft replication, and `ans:<project>/<secret>#<field>` render-time placeholders.

Non-negotiables:
- Only ans-backend holds the key; clients and Git never do.
- Every value operation authorizes the caller; deny by default; tokens are hash-only; the root token is config-only.
- Unresolved or unauthorized placeholders fail the render, never empty.
- Plaintext never appears in Git, logs, audit, Raft logs, or Kubernetes Secrets.
- Scoped identities have viewer/editor roles on a project or project/secret; per-field ACL needs amendment.
- Projects contain secrets with fields; schema 3 index + per-secret records only, no legacy reader.
- The placeholder grammar is a public contract; this version replaces `ans:<name>#<field>`.

Architecture:
- Go single binary; 3-node Raft StatefulSet with TLS peers and a bbolt FSM; encrypted index + per-secret records.
- Writes go through the leader; encrypt before apply; ciphertext-only log.
- ans-backend = API + crypto + storage + UI; ans CLI = client + CMP resolver.

Workflow:
- Spec before code; tasks derive from it; branch per feature.
- Every `[x]` task has `Proof:`; `speckeep check` must pass.
- Restore is exercised before archive.

Languages: docs=en, agent=en, comments=en

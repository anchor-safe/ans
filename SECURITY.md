# Security policy

## Supported versions

Anchor Safe is pre-1.0. Security fixes land on the latest minor line and are
released as patch versions.

| Version | Supported |
|---------|-----------|
| 0.7.x   | yes       |
| < 0.7   | no        |

Upgrade guidance is in [docs/runbook.md](docs/runbook.md) and
[docs/release.md](docs/release.md). Schema 4 has no migration path; a security
fix that changes storage requires a fresh install and a data rebuild.

## Reporting a vulnerability

Do not open a public issue for a suspected vulnerability and do not include real
secrets, tokens, keys or customer data in a report.

Use GitHub private vulnerability reporting:

<https://github.com/anchor-safe/ans/security/advisories/new>

Please include:

- affected version or commit,
- deployment shape (Compose, single-node, Raft, Anchorage, Argo CD plugin),
- reproduction steps and the smallest proof that shows the impact,
- whether plaintext, keys, tokens or audit data were exposed.

If GitHub private reporting is unavailable, open a minimal public issue that
says only that you have a security report and ask for a private channel.

## Response targets

These are best-effort targets, not a commercial SLA:

- acknowledgement within 3 business days,
- initial triage and severity within 7 business days,
- critical fix or documented mitigation within 30 days,
- coordinated disclosure after a fix is released, or after 90 days when a fix
  cannot be produced.

## Scope

In scope: the backend, CLI, web UI, Argo CD plugin image, Helm chart and default
Compose files in this repository.

Out of scope: misconfigured clusters, stolen cluster-admin credentials, a stolen
root token with full cluster access, compromised S3 accounts, unsupported
forks, and third-party services (Argo CD, Kubernetes, the S3 provider).

The security model and its limits are described in
[docs/auth.md](docs/auth.md), [docs/anchorage.md](docs/anchorage.md) and
[docs/runbook.md](docs/runbook.md). A cluster administrator who can read the
keyset Secret or the Anchorage token can decrypt stored values; that is part of
the trust model, not a vulnerability.

## Hardening checklist

Before exposing an installation:

- terminate TLS in front of the backend and disable plaintext exposure,
- rotate the generated root token and keep it as break-glass only,
- issue scoped identities for people and CI,
- enable backups, key escrow and retention, and prove a restore,
- enable the PodDisruptionBudget and NetworkPolicy values,
- ship audit logs to your SIEM and alert on dropped audit events.

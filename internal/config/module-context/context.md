# internal/config — backend configuration

## Purpose

Resolve backend configuration with precedence flags > environment > file >
defaults and produce a redacted startup summary.

## Responsibilities

- Owns: flags, Viper bindings, duration/boolean parsing, token-file loading,
  validation and redaction for listen/store/key/token, audit, backup, escrow,
  Raft and Argo refresh.
- Does not own: wiring or feature behavior.

## How it works

- `NewFlagSet` declares flags; `Load` binds flags/env/file and reads token files.
- `Validate` aggregates missing/invalid settings; disabled features are skipped.
- `Redacted` reports `set`/`unset` for tokens and credentials.

## Key files

- `config.go`, `config_test.go`.

## Contracts

- `ANS_*` environment prefix; `argocd.*` maps to `ANS_ARGOCD_*`.
- Argo refresh requires URL, token, namespace, positive debounce/concurrency/
  timeout and non-negative retries when enabled.
- `ANS_ARGOCD_REFRESH_*` controls debounce/concurrency/timeout/retries.

## Gotchas

- Never log tokens or S3 secrets.
- `argocd.refresh` is disabled by default.
- Token files are trimmed; blank tokens are rejected.

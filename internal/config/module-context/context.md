# internal/config — backend configuration

## Purpose

Resolve backend configuration with precedence flags > environment > file >
defaults and produce a redacted startup summary.

## Responsibilities

- Owns: flags, Viper bindings, duration/boolean parsing, token-file loading,
  base-path normalization, validation and redaction for listen/store/key/token,
  audit, backup, escrow, Raft and Argo refresh.
- Does not own: wiring or feature behavior.

## How it works

- `NewFlagSet` declares flags; `Load` binds flags/env/file and reads token files.
- `Load` normalizes `basePath` to empty or a leading-slash prefix without a
  trailing slash; `Validate` rejects a non-normalized value.
- `Validate` aggregates missing/invalid settings; disabled features are skipped.
- `Redacted` reports `set`/`unset` for tokens and credentials.

## Key files

- `config.go`, `config_test.go`.

## Contracts

- `ANS_*` environment prefix; `argocd.*` maps to `ANS_ARGOCD_*`.
- `ANS_BASE_PATH` / `--base-path`; empty or `/` means root, otherwise `/ans`.
- Argo refresh requires URL, token, namespace, positive debounce/concurrency/
  timeout and non-negative retries when enabled.
- `ANS_ARGOCD_REFRESH_*` controls debounce/concurrency/timeout/retries/sync/
  sync timeout; `argocd.refresh.sync` defaults to `true` and
  `argocd.refresh.syncTimeout` defaults to `5m`.

## Gotchas

- Never log tokens or S3 secrets.
- `argocd.refresh` is disabled by default.
- Token files are trimmed; blank tokens are rejected.
- A base path must start with `/`, contain no `..`, query, fragment or `//`;
  trailing slashes are normalized away.

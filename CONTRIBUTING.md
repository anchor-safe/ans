# Contributing

Anchor Safe is a self-hosted secret store: a change that leaks a value, weakens
authorization, or makes a failed write look successful is not acceptable even
if the happy path works.

## Development setup

- Go 1.26 (`go.mod`).
- Node 22 and npm for the UI.
- Docker for Compose and image builds, optionally kind for the Anchorage e2e.
- Helm 3.18 for chart checks.

```bash
make build          # backend and CLI
make ui             # build the embedded UI
make dev            # single-node Compose stack
```

Module context lives next to the code (`<module>/module-context/context.md`).
Read the context of the area you touch before changing its contract.

## Before a pull request

Run the same gates as CI:

```bash
make verify          # go vet + go test -race ./...
make ui-check        # UI typecheck, tests and build
make helm-lint       # chart lint and render checks
bash test/helm/plugin-token-bootstrap.sh
```

If you change storage, the HTTP API, auth, the Argo CD plugin or the Helm
values, add focused tests and update the matching docs and module changelog
fragment.

## Rules

- Never commit secrets, tokens, keys, real passphrases or captured customer
  data. Test fixtures use obvious fakes such as `s3cr3t-value`.
- Never weaken a test or an acceptance criterion to make a change pass.
- Keep plaintext out of Git, logs, audit, Raft and Kubernetes Secrets.
- Fail closed on unresolved references and authorization errors.
- Preserve the storage schema unless the change explicitly includes a migration
  and a rollback story.
- Use conventional commit subjects (`feat:`, `fix:`, `docs:`, `chore:`).
- Sign off commits (`git commit -s`) to certify the Developer Certificate of
  Origin. Contributions are accepted under the Apache License 2.0; there is no
  separate CLA.

## Security reports

Do not open a public issue. Follow [SECURITY.md](SECURITY.md).

## License

By contributing you agree that your contribution is licensed under the Apache
License, Version 2.0 (see [LICENSE](LICENSE)).

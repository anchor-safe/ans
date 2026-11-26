# CLI substitution demo

Seeds fake secrets and renders [`manifest.yaml`](manifest.yaml) through `ans resolve`. Use it to try `project/secret#field` against a real backend.

## Prerequisites

A schema-2 backend on `http://127.0.0.1:8080`. The compose service from the repository root is enough:

```bash
make dev   # builds the image and starts the single-node backend
```

Default root token: `dev-token-0123456789`. Override `ANS_BACKEND` / `ANS_TOKEN` for another backend. The script builds `./bin/ans` on first use.

> A backend with schema-1 data rejects requests with `schema_unsupported`. Back up and reset `data/` and `devkeys/` before using this example.

## Run

```bash
./examples/cli/run.sh
```

The script creates `payments`, two secrets and these fake fields:

| Reference | Value | Shown as |
|---|---|---|
| `payments/database#host` | `db.internal` | `<database#host>` |
| `payments/database#user` | `app` | `<database#user>` |
| `payments/database#password` | `p@ss w0rd/42` | `<database#password>`, `b64`, escaped reference |
| `payments/database#dsn` | `postgres://app:p@ss w0rd/42@db:5432/app` | output only |
| `payments/database#token` | `tok_live_demo` | `<database#token\|sha256sum>` |
| `payments/config#bundle` | `{"db":{"host":"db.internal","port":5432}}` | `jsonPath(.db.host)` |
| `payments/config#list` | `alpha;beta;gamma` | `split(;).1` |

Expected result:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: payments-secrets
  annotations:
    anchor-safe.github.io/project: payments
type: Opaque
stringData:
  DB_HOST: db.internal
  DB_USER: app
  DB_PASSWORD: p@ss w0rd/42
  TOKEN_SHA256: b502e13cfc62ef4271dcc36ea1a9c1771cb83716220c70a677ca120285050218
  # Escaping a short token keeps the angle brackets literal.
  literal_angle: '<not-a-ref>'
data:
  DB_PASSWORD_B64: cEBzcyB3MHJkLzQy
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: payments-config
data:
  db_host: db.internal
  db_port: 5432
  second_item: beta
  # Escaping an explicit reference keeps it literal in any document.
  literal_ref: '<ans:payments/database#password>'
```

## What the example shows

- Explicit `<ans:project/secret#field>` references work in any YAML document, inside plain scalars or inside a larger string; bare `ans:` remains an inline alias.
- Short `<secret#field>` tokens work only in a document carrying `anchor-safe.github.io/project`; the annotation does not leak to other documents in the stream.
- Operations apply left to right: `b64`, `url`, `sha256sum`, `jsonPath(...)`, `split(;).N`. The full list is in [`docs/argo.md`](../../docs/argo.md#grammar).
- `\ans:` produces a literal `ans:` anywhere; `\<` produces a literal `<` only inside an annotated document.
- The old `ans:project#field` and `<field>` forms are rejected by this release.

Try a single reference without a file:

```bash
printf 'value: <ans:payments/config#list|split(;).2>\n' | ./bin/ans resolve
printf 'value: <ans:payments/config#bundle|jsonPath(.db.port)>\n' | ./bin/ans resolve
```

Inspect the stored structure:

```bash
./bin/ans secrets payments
./bin/ans fields payments/database
./bin/ans get payments/database#password
```

The values in this demo are fake and the resolved output prints them on purpose. `ans resolve` emits plaintext; do not pipe real secrets into a shared terminal or CI log.

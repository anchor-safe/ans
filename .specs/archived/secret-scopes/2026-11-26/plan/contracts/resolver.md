# Anchor Safe: Resolver Contract

## Scope

- Related acceptance IDs: `AC-002`, `AC-003`, `AC-011`, `AC-016`, `AC-017`
- Related decision IDs: `DEC-008`

## Grammar

```
wrapped       = "<ans:" project "/" secret "#" field operations? ">"   ; canonical
inline        = "ans:" project "/" secret "#" field operations?         ; alias for larger scalars
generic       = "<" secret "#" field operations? ">"                    ; annotated documents only
operations    = "|" op ( "|" op )*
project       = [a-z0-9] [a-z0-9.-]{0,62}
secret        = [a-z0-9] [a-z0-9._-]{0,127}
field         = [a-z0-9] [a-z0-9._-]{0,127}
```

- `/` separates project and secret; `#` separates secret and field; `|` starts operations.
- A name may not contain `/` or `#`; this keeps the parse unambiguous.
- The field is mandatory. There is no `ans:project/secret` form and no `ans:project#field` form. The wrapped form is canonical; the bare form is accepted for inline scalars.
- Operations and their arguments are unchanged (`b64`, `url`, `json`, `int`, `float`, `bool`, `sha256sum`, `jsonParse`, `jsonPath(...)`, `yamlPath(...)`, `split(sep).N`).
- Escapes: `\ans:` yields a literal `ans:` anywhere; `\<ans:` yields a literal `<ans:` anywhere; `\<` yields a literal `<` inside an annotated document.
- Base64-aware substitution is unchanged: when a scalar is valid base64 whose decoded text contains an `ans:` reference, the decoded text is resolved and re-encoded.

## Annotation Scope

- Annotation: `anchor-safe.github.io/project: <project>` on a YAML document.
- Inside that document only, `<secret#field>` resolves against the annotated project.
- The annotation does not leak to other documents in the stream.
- `<...>` text that does not match the generic grammar is left untouched; a matching generic token with an unknown secret or field fails the render.

## Failure Semantics

- A string beginning with `ans:` that does not parse as a reference is a parse error; the render fails instead of emitting a literal placeholder.
- An unknown project, secret or field returns `reference_not_found` and fails the whole render; no values are emitted.
- A forbidden reference returns `forbidden` with the offending `project/secret#field` keys and fails the whole render.
- An invalid operation, argument or selector fails the render with `invalid_op`.
- The resolver never substitutes a partial batch when any reference fails.

## Examples

```yaml
data:
  password: <ans:payments/database#password>
  dsn: postgres://app:<ans:payments/database#password>@db:5432/app
  hashed: <ans:payments/database#token|sha256sum>
  host: <ans:payments/config#bundle|jsonPath(.db.host)>
  second: <ans:payments/database#dsn|split(;).1>
```

```yaml
apiVersion: v1
kind: Secret
metadata:
  annotations:
    anchor-safe.github.io/project: payments
stringData:
  password: <database#password>
  token: <database#token|b64>
```

## Compatibility

- This is a hard break: `ans:payments#password` and `<password>` no longer resolve; the first is a parse error and the second is left untouched. The canonical form is wrapped; the bare `ans:project/secret#field` alias remains for inline strings.
- The filter, the CMP plugin, `ans resolve`, the CLI `generate` command and every example use the new grammar in the same release.
- Old manifests must be updated before upgrading; the runbook calls this out.

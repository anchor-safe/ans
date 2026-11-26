# `ans resolve` Filter Contract

## Scope

- Related acceptance IDs: `AC-001`..`AC-011`, `AC-013`
- Related decision IDs: `DEC-001`..`DEC-006`, `DEC-010`

## CLI-001 Invocation

- Purpose: replace every Anchor Safe reference in a rendered YAML stream with its value.
- Trigger: `ans resolve` as a pipeline stage; also the CMP generate step.
- Inputs:
  - stdin - YAML stream, one or more documents; empty input is valid.
  - `--config` - path to a YAML config file with `backend`, `token`, `token_file`.
  - `--backend` - base URL; default `ANS_BACKEND` then the config file.
  - `--token`, `--token-file` - credentials; default `ANS_TOKEN`/`ANS_TOKEN_FILE` then the config file.
- Precedence: flags > environment > config file > defaults; the same resolution applies to `ans resolve`, `ans generate` and every other `ans` command.
- Outputs:
  - stdout - the transformed stream with the same document count and order.
  - stderr - human diagnostics only.
- Errors:
  - exit `0` - success.
  - exit `1` - render failure: malformed YAML, invalid reference, unsupported operation, missing reference, auth failure, backend unavailable, or more than 256 distinct references.
  - exit `2` - usage error (unknown flag).
- Idempotency / Ordering: stateless; the same input and backend state produce byte-identical output. Exactly one resolve request per invocation.
- Notes:
  - On any error stdout MUST be empty; callers rely on this to avoid partial applies.
  - Diagnostics MUST NOT contain values; they may contain project and field names.

## CLI-002 Reference Grammar

```
reference := "ans:" project "#" field { "|" op }
op        := name [ "(" arg ")" ] [ "." selector ]
name      := "b64" | "url" | "json" | "int" | "float" | "bool"
           | "sha256sum" | "jsonParse" | "jsonPath" | "yamlPath" | "split"
arg       := any character except an unescaped ")" ; "," is allowed; "\\)" is a literal ")"
selector  := decimal digits, zero-based; valid only for split
project   := [a-z0-9][a-z0-9.-]{0,62}
field     := [a-z0-9][a-z0-9._-]{0,127}
generic   := "<" field { "|" op } ">"   ; only inside an annotated document
escape    := "\ans:" | "\<"
```

- References are replaced inside YAML scalars, including when surrounded by other text.
- Operations apply left to right; the result of one operation is the input of the next.
- `sha256sum` takes no argument; `jsonParse` takes none; `jsonPath`/`yamlPath` require an expression; `split` requires a non-empty separator and a selector.
- `\ans:` is emitted as `ans:` and `\<` as `<`, with no substitution.
- A reference in a mapping key is an error, not a substitution.
- Any token starting with `ans:` that does not match the grammar is an error, never left as-is.
- A generic `<...>` token that does not match the field grammar is left untouched; a matching one with no value is an error.

## CLI-003 CMP Plugin Definition

- Plugin name: `ans`.
- Discovery: the source root contains `ans.yaml`; applications without it render natively.
- Generate: render with the source's native tool (Helm or Kustomize) and pipe into `ans resolve`.
- Environment: the plugin reads `ARGOCD_APP_NAME`, `ARGOCD_APP_NAMESPACE` and `ARGOCD_APP_SOURCE_*` for diagnostics only; credentials come from the mounted Secret.
- Image contents: `ans`, `helm` and `kustomize` at versions pinned by the chart.
- Timeouts: a backend call that exceeds the render timeout fails the render; there is no retry that could apply an older value.

## CLI-004 Error Taxonomy

| Code | Trigger | Message contains |
|---|---|---|
| `invalid_reference` | token starts with `ans:` but does not match the grammar | the offending token up to the field |
| `unsupported_op` | unknown `|op` | the operation name |
| `invalid_op_argument` | missing, unbalanced or unexpected argument; argument on a no-argument op | the operation name |
| `index_out_of_range` | `split` selector beyond the produced elements | the index and the element count |
| `too_many_references` | more than 256 distinct references | the limit |
| `reference_not_found` | backend `404 not_found` | the `missing` list |
| `unauthenticated` | backend `401` or missing token | "check the token" |
| `backend_unavailable` | connection error or `5xx` | backend URL and error code |
| `invalid_yaml` | input is not a YAML stream | document index |

All render failures exit `1`; the code appears in the stderr message, not in stdout.

## CLI-005 Annotation-Based Generic Placeholders

- Annotation: `anchor-safe.github.io/project: <project>` on the resource that contains the tokens.
- Scope: the annotation applies to its own document only; sibling documents in the same stream are untouched.
- Tokens: `<field>` and `<field|op...>`, where `field` matches the field grammar. They resolve against the annotated project.
- Non-matching text: any other `<...>` inside an annotated document is emitted unchanged, so XML, comparisons and prose survive.
- Escaping: `\<field>` becomes `<field>` and is never resolved.
- Missing value: a token that matches the field grammar but has no stored value fails the render; it never survives into the output.
- Precedence: a generic token is resolved only when no `ans:` reference covers the same text; `ans:` references always win.

## Notes

- The filter never writes files and never calls Kubernetes; its only network peer is the backend.
- The annotation domain is provisional until the product owns a domain; renaming it is a breaking change for annotated resources.
- The 256-reference cap mirrors the backend contract; the filter rejects locally before calling.
- If the backend contract changes, this file and the filter must change together.

# internal/resolve — reference grammar and substitution

## Purpose

Parse and substitute `<ans:project/env/secret#field>` and annotation-scoped
`<secret#field>` tokens in YAML streams.

## Responsibilities

- Owns: scanner, reference grammar, operations, base64-aware substitution,
  annotation scope, fail-closed batch processing and `Collect`.
- Does not own: backend access, HTTP or Argo refresh.

## How it works

- `Process` inspects documents, collects distinct refs, calls the backend once,
  then substitutes text/base64; any missing/forbidden ref fails the stream.
- `Collect` returns the same refs without resolving, so the CMP plugin can
  register them before a failure.
- Annotation-scoped short tokens apply only to their own document.

## Key files

- `parse.go`, `ops.go`, `resolve.go`, `annotations.go`.

## Contracts

- Old `ans:project#field`/bare forms are parse errors.
- Operations apply left to right; `b64`, `url`, `json`, `sha256sum`,
  `jsonPath`, `yamlPath`, `split` and typed canonicalizers are supported.
- The max distinct refs per request is 256.
- Project and secret segments are lowercase; the field segment after `#` accepts mixed case (`appType`, `ApiKey`).

## Gotchas

- Never emit a partially resolved stream.
- A resolved value may contain text that looks like a token; only the original
  stream is scanned.
- Keep annotation scope per document.

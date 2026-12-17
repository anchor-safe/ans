import { describe, expect, it } from 'vitest'
import { fieldsToEnv, fieldsToYAML, parseEnv, parseSecretImport } from './secretFormats'

describe('secret formats', () => {
  it('serializes sorted .env and YAML with safely quoted values', () => {
    const fields = { password: 'p@ss w0rd/42', user: 'app', note: 'line1\nline2' }
    expect(fieldsToEnv(fields)).toBe(
      'note="line1\\nline2"\npassword="p@ss w0rd/42"\nuser="app"\n',
    )
    expect(fieldsToYAML(fields)).toBe(
      'note: "line1\\nline2"\npassword: "p@ss w0rd/42"\nuser: "app"\n',
    )
    expect(fieldsToEnv({})).toBe('')
    expect(fieldsToYAML({})).toBe('')
  })

  it('parses comments, export, quotes, escapes and inline comments', () => {
    const parsed = parseEnv(`# comment
export USER=app
PASSWORD="p@ss \\"w0rd\\"/42"
MULTI="line1\\nline2"
SINGLE='raw # value'
PLAIN=hello world # trailing comment
HASH=#value
`)
    expect(parsed).toEqual({
      USER: 'app',
      PASSWORD: 'p@ss "w0rd"/42',
      MULTI: 'line1\nline2',
      SINGLE: 'raw # value',
      PLAIN: 'hello world',
      HASH: '#value',
    })
    expect(parseEnv(fieldsToEnv(parsed))).toEqual(parsed)
  })

  it('rejects invalid .env lines and duplicates', () => {
    expect(() => parseEnv('NO_EQUALS')).toThrow(/expected KEY=value/)
    expect(() => parseEnv('bad key=value')).toThrow(/field/)
    expect(() => parseEnv('a=1\na=2')).toThrow(/duplicated/)
    expect(() => parseEnv('a=""')).toThrow(/needs a value/)
    expect(() => parseEnv('a="unterminated')).toThrow(/unterminated/)
    expect(() => parseEnv('a="ok" extra')).toThrow(/unexpected text/)
  })

  it('dispatches imports by extension or JSON shape', () => {
    expect(parseSecretImport('secret.json', '{"user":"app","nested":{"a":1}}')).toEqual({
      user: 'app',
      nested: '{"a":1}',
    })
    expect(parseSecretImport('app.env', 'USER=app\n')).toEqual({ USER: 'app' })
    expect(parseSecretImport('values.txt', '{"user":"app"}')).toEqual({ user: 'app' })
    expect(() => parseSecretImport('bad.json', 'not json')).toThrow()
  })
})

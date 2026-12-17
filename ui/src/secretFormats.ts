import { parseFieldsJSON } from './json'

const fieldNamePattern = /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/

function sortedFields(fields: Record<string, string>): Array<[string, string]> {
  return Object.entries(fields).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
}

export function fieldsToEnv(fields: Record<string, string>): string {
  const entries = sortedFields(fields)
  if (entries.length === 0) {
    return ''
  }
  return entries.map(([name, value]) => `${name}=${JSON.stringify(value)}`).join('\n') + '\n'
}

export function fieldsToYAML(fields: Record<string, string>): string {
  const entries = sortedFields(fields)
  if (entries.length === 0) {
    return ''
  }
  return entries.map(([name, value]) => `${name}: ${JSON.stringify(value)}`).join('\n') + '\n'
}

function trailingComment(value: string, line: number): string {
  const trimmed = value.trimStart()
  if (trimmed === '' || trimmed.startsWith('#')) {
    return ''
  }
  throw new Error(`Line ${line}: unexpected text after the closing quote.`)
}

function parseQuoted(raw: string, line: number): string {
  const quote = raw[0]
  if (quote === "'") {
    const end = raw.indexOf("'", 1)
    if (end === -1) {
      throw new Error(`Line ${line}: unterminated single-quoted value.`)
    }
    trailingComment(raw.slice(end + 1), line)
    return raw.slice(1, end)
  }
  let out = ''
  for (let i = 1; i < raw.length; i++) {
    const char = raw[i]
    if (char === '"') {
      trailingComment(raw.slice(i + 1), line)
      return out
    }
    if (char === '\\') {
      if (i + 1 >= raw.length) {
        throw new Error(`Line ${line}: unterminated double-quoted value.`)
      }
      const next = raw[++i]
      out += next === 'n' ? '\n' : next === 'r' ? '\r' : next === 't' ? '\t' : next
      continue
    }
    out += char
  }
  throw new Error(`Line ${line}: unterminated double-quoted value.`)
}

function parseEnvValue(raw: string, line: number): string {
  const trimmed = raw.trim()
  if (trimmed.startsWith('"') || trimmed.startsWith("'")) {
    return parseQuoted(trimmed, line)
  }
  let comment = trimmed.length
  for (let i = 1; i < trimmed.length; i++) {
    if (trimmed[i] === '#' && /\s/.test(trimmed[i - 1])) {
      comment = i
      break
    }
  }
  return trimmed.slice(0, comment).trim()
}

export function parseEnv(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  const lines = text.replace(/\r\n?/g, '\n').split('\n')
  for (let index = 0; index < lines.length; index++) {
    const lineNumber = index + 1
    let line = lines[index].trim()
    if (line === '' || line.startsWith('#')) {
      continue
    }
    if (line.startsWith('export ')) {
      line = line.slice('export '.length).trim()
    }
    const split = line.indexOf('=')
    if (split === -1) {
      throw new Error(`Line ${lineNumber}: expected KEY=value.`)
    }
    const name = line.slice(0, split).trim()
    if (!fieldNamePattern.test(name)) {
      throw new Error(
        `Line ${lineNumber}: field "${name}" must use letters, digits, dots, dashes or underscores and start with a letter or digit.`,
      )
    }
    if (Object.prototype.hasOwnProperty.call(out, name)) {
      throw new Error(`Line ${lineNumber}: field "${name}" is duplicated.`)
    }
    const value = parseEnvValue(line.slice(split + 1), lineNumber)
    if (value === '') {
      throw new Error(`Line ${lineNumber}: field "${name}" needs a value.`)
    }
    out[name] = value
  }
  return out
}

export function parseSecretImport(filename: string, text: string): Record<string, string> {
  const lower = filename.toLowerCase()
  if (lower.endsWith('.json') || (!lower.endsWith('.env') && text.trimStart().startsWith('{'))) {
    return parseFieldsJSON(text)
  }
  return parseEnv(text)
}

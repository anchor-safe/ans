const fieldNamePattern = /^[a-z0-9][a-z0-9._-]{0,127}$/

function validFieldName(name: string): boolean {
  return fieldNamePattern.test(name)
}

export interface FieldRow {
  key: string
  value: string
}

export function fieldsToRows(fields: Record<string, string>): FieldRow[] {
  return Object.keys(fields)
    .sort()
    .map((key) => ({ key, value: fields[key] }))
}

export function rowsToFields(rows: FieldRow[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const row of rows) {
    const key = row.key.trim()
    if (key === '' && row.value === '') {
      continue
    }
    if (key === '') {
      throw new Error('Every field needs a name.')
    }
    if (!validFieldName(key)) {
      throw new Error(`Field "${key}" must use lowercase letters, digits, dots, dashes or underscores and start with a letter or digit.`)
    }
    if (row.value === '') {
      throw new Error(`Field "${key}" needs a value.`)
    }
    if (Object.prototype.hasOwnProperty.call(out, key)) {
      throw new Error(`Field "${key}" is duplicated.`)
    }
    out[key] = row.value
  }
  return out
}

export function fieldsToJSON(fields: Record<string, string>): string {
  return JSON.stringify(fields, null, 2)
}

export function parseFieldsJSON(text: string): Record<string, string> {
  let raw: unknown
  try {
    raw = JSON.parse(text)
  } catch {
    throw new Error('The JSON is not valid.')
  }
  if (raw === null || typeof raw !== 'object' || Array.isArray(raw)) {
    throw new Error('The JSON must be an object of string values.')
  }
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    const name = key.trim()
    if (name === '') {
      throw new Error('Field names must not be empty.')
    }
    if (!validFieldName(name)) {
      throw new Error(`Field "${name}" must use lowercase letters, digits, dots, dashes or underscores and start with a letter or digit.`)
    }
    if (typeof value !== 'string') {
      throw new Error(`Field "${name}" must be a string.`)
    }
    if (value === '') {
      throw new Error(`Field "${name}" needs a value.`)
    }
    out[name] = value
  }
  return out
}

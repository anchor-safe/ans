export type JsonType = 'string' | 'number' | 'boolean' | 'null' | 'object' | 'array'

export type JsonObject = { [key: string]: JsonValue }
export type JsonArray = JsonValue[]
export type JsonValue = string | number | boolean | null | JsonObject | JsonArray

export function isJsonObject(value: JsonValue): value is JsonObject {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

export function isStructured(value: JsonValue): value is JsonObject | JsonArray {
  return value !== null && typeof value === 'object'
}

export function jsonType(value: JsonValue): JsonType {
  if (value === null) {
    return 'null'
  }
  if (Array.isArray(value)) {
    return 'array'
  }
  if (typeof value === 'object') {
    return 'object'
  }
  if (typeof value === 'string') {
    return 'string'
  }
  if (typeof value === 'number') {
    return 'number'
  }
  if (typeof value === 'boolean') {
    return 'boolean'
  }
  return 'null'
}

// parseStructuredJson returns only object/array JSON, matching how the secret
// editor decides that a field is structured.
export function parseStructuredJson(text: string): JsonObject | JsonArray | undefined {
  const trimmed = text.trim()
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) {
    return undefined
  }
  try {
    const parsed: unknown = JSON.parse(trimmed)
    if (parsed === null || typeof parsed !== 'object') {
      return undefined
    }
    return parsed as JsonObject | JsonArray
  } catch {
    return undefined
  }
}

export function convertType(value: JsonValue, type: JsonType): JsonValue {
  if (jsonType(value) === type) {
    return value
  }
  switch (type) {
    case 'string':
      return value !== null && typeof value === 'object' ? JSON.stringify(value) : String(value)
    case 'number': {
      const number = typeof value === 'number' ? value : Number(value)
      return Number.isFinite(number) ? number : 0
    }
    case 'boolean':
      return value === true || value === 'true'
    case 'null':
      return null
    case 'object':
      return {}
    case 'array':
      return []
  }
}

export function summarizeJson(value: JsonObject | JsonArray): string {
  const count = Array.isArray(value) ? value.length : Object.keys(value).length
  if (Array.isArray(value)) {
    return `${count} ${count === 1 ? 'item' : 'items'}`
  }
  return `${count} ${count === 1 ? 'key' : 'keys'}`
}

export function nextKey(object: JsonObject, base = 'key'): string {
  if (!Object.prototype.hasOwnProperty.call(object, base)) {
    return base
  }
  let index = 2
  while (Object.prototype.hasOwnProperty.call(object, `${base}${index}`)) {
    index += 1
  }
  return `${base}${index}`
}

// validateJsonValue protects the tree from states JSON.stringify would silently
// accept: empty keys and non-finite numbers.
export function validateJsonValue(value: JsonValue): string | null {
  if (typeof value === 'number' && !Number.isFinite(value)) {
    return 'Numbers must be finite.'
  }
  if (Array.isArray(value)) {
    for (const item of value) {
      const error = validateJsonValue(item)
      if (error !== null) {
        return error
      }
    }
    return null
  }
  if (value !== null && typeof value === 'object') {
    const seen = new Set<string>()
    for (const [key, child] of Object.entries(value)) {
      if (key.trim() === '') {
        return 'Keys must not be empty.'
      }
      if (seen.has(key)) {
        return `Key "${key}" is duplicated.`
      }
      seen.add(key)
      const error = validateJsonValue(child)
      if (error !== null) {
        return error
      }
    }
  }
  return null
}

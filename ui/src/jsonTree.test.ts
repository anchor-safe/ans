import { describe, expect, it } from 'vitest'
import {
  convertType,
  isStructured,
  jsonType,
  nextKey,
  parseStructuredJson,
  summarizeJson,
  validateJsonValue,
} from './jsonTree'

describe('jsonTree', () => {
  it('parses only structured JSON', () => {
    expect(parseStructuredJson('{"a":1}')).toEqual({ a: 1 })
    expect(parseStructuredJson('[1,2]')).toEqual([1, 2])
    expect(parseStructuredJson('123')).toBeUndefined()
    expect(parseStructuredJson('"text"')).toBeUndefined()
    expect(parseStructuredJson('{"a":}')).toBeUndefined()
  })

  it('reports JSON types', () => {
    expect(jsonType('text')).toBe('string')
    expect(jsonType(1)).toBe('number')
    expect(jsonType(false)).toBe('boolean')
    expect(jsonType(null)).toBe('null')
    expect(jsonType({})).toBe('object')
    expect(jsonType([])).toBe('array')
    expect(isStructured(null)).toBe(false)
    expect(isStructured([])).toBe(true)
  })

  it('converts between types', () => {
    expect(convertType('12', 'number')).toBe(12)
    expect(convertType(12, 'string')).toBe('12')
    expect(convertType('false', 'boolean')).toBe(false)
    expect(convertType({ a: 1 }, 'string')).toBe('{"a":1}')
    expect(convertType('x', 'null')).toBeNull()
    expect(convertType('x', 'object')).toEqual({})
    expect(convertType('x', 'array')).toEqual([])
    expect(convertType('text', 'string')).toBe('text')
  })

  it('summarizes objects and arrays', () => {
    expect(summarizeJson({ a: 1 })).toBe('1 key')
    expect(summarizeJson({ a: 1, b: 2 })).toBe('2 keys')
    expect(summarizeJson([1])).toBe('1 item')
    expect(summarizeJson([1, 2])).toBe('2 items')
  })

  it('picks a unique key', () => {
    expect(nextKey({})).toBe('key')
    expect(nextKey({ key: '' })).toBe('key2')
    expect(nextKey({ key: '', key2: '' })).toBe('key3')
  })

  it('rejects empty keys and non-finite numbers', () => {
    expect(validateJsonValue({ '': 'x' })).toBe('Keys must not be empty.')
    expect(validateJsonValue({ nested: { '': 'x' } })).toBe('Keys must not be empty.')
    expect(validateJsonValue([Number.NaN])).toBe('Numbers must be finite.')
    expect(validateJsonValue({ a: 1, b: ['x', true, null] })).toBeNull()
  })
})

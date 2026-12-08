import { describe, expect, it } from 'vitest'
import { fieldsToJSON, fieldsToRows, parseFieldsJSON, rowsToFields, structuredJson } from './json'

describe('secret json helpers', () => {
  it('round-trips fields and rows', () => {
    const fields = { user: 'app', password: 's3cr3t' }
    expect(rowsToFields(fieldsToRows(fields))).toEqual(fields)
    expect(parseFieldsJSON(fieldsToJSON(fields))).toEqual(fields)
  })

  it('ignores blank rows', () => {
    expect(rowsToFields([{ key: '', value: '' }, { key: 'user', value: 'app' }])).toEqual({ user: 'app' })
  })

  it('rejects invalid rows', () => {
    expect(() => rowsToFields([{ key: '', value: 'x' }])).toThrow(/name/)
    expect(() => rowsToFields([{ key: 'user', value: '' }])).toThrow(/value/)
    expect(() =>
      rowsToFields([
        { key: 'user', value: 'a' },
        { key: 'user', value: 'b' },
      ]),
    ).toThrow(/duplicated/)
  })

  it('accepts mixed-case field names', () => {
    expect(rowsToFields([{ key: 'appType', value: 'x' }])).toEqual({ appType: 'x' })
    expect(parseFieldsJSON('{"App":"x"}')).toEqual({ App: 'x' })
  })

  it('rejects field names with spaces or a leading separator', () => {
    expect(() => rowsToFields([{ key: '-bad', value: 'x' }])).toThrow(/letters/)
    expect(() => rowsToFields([{ key: 'bad name', value: 'x' }])).toThrow(/letters/)
  })

  it('serializes nested JSON values to field strings', () => {
    expect(parseFieldsJSON('{"test":{"value":1},"list":[1,2],"n":2,"ok":true,"nil":null}')).toEqual({
      test: '{"value":1}',
      list: '[1,2]',
      n: '2',
      ok: 'true',
      nil: 'null',
    })
  })

  it('shows stored objects and arrays as structured JSON', () => {
    const text = fieldsToJSON({ test: '{"value":1}', list: '[1,2]', plain: 'text', number: '2' })
    expect(JSON.parse(text)).toEqual({
      test: { value: 1 },
      list: [1, 2],
      plain: 'text',
      number: '2',
    })
  })

  it('only treats object and array text as structured', () => {
    expect(structuredJson('{"a":1}')).toEqual({ a: 1 })
    expect(structuredJson('[1,2]')).toEqual([1, 2])
    expect(structuredJson('123')).toBeUndefined()
    expect(structuredJson('{')).toBeUndefined()
  })

  it('rejects invalid JSON shapes', () => {
    expect(() => parseFieldsJSON('{')).toThrow(/not valid/)
    expect(() => parseFieldsJSON('[]')).toThrow(/object/)
    expect(() => parseFieldsJSON('{"a":""}')).toThrow(/value/)
  })
})

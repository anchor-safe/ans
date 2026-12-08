import { describe, expect, it } from 'vitest'
import { fieldsToJSON, fieldsToRows, parseFieldsJSON, rowsToFields } from './json'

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

  it('rejects field names the API cannot store', () => {
    expect(() => rowsToFields([{ key: 'appType', value: 'x' }])).toThrow(/lowercase/)
    expect(() => rowsToFields([{ key: '-bad', value: 'x' }])).toThrow(/lowercase/)
    expect(() => parseFieldsJSON('{"App":"x"}')).toThrow(/lowercase/)
  })

  it('rejects invalid JSON shapes', () => {
    expect(() => parseFieldsJSON('{')).toThrow(/not valid/)
    expect(() => parseFieldsJSON('[]')).toThrow(/object/)
    expect(() => parseFieldsJSON('{"n":1}')).toThrow(/string/)
    expect(() => parseFieldsJSON('{"a":""}')).toThrow(/value/)
  })
})

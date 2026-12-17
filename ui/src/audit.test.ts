import { describe, expect, it } from 'vitest'
import { auditDraftFromQuery, auditFiltersFromDraft, auditQuery, rfc3339 } from './audit'

describe('auditQuery', () => {
  it('sets the default limit and omits empty filters', () => {
    const query = auditQuery({ op: ' reveal ', project: '', caller: 'alice' })
    const params = new URLSearchParams(query)
    expect(params.get('limit')).toBe('100')
    expect(params.get('op')).toBe('reveal')
    expect(params.get('caller')).toBe('alice')
    expect(params.get('project')).toBeNull()
  })

  it('adds a cursor only when present', () => {
    expect(new URLSearchParams(auditQuery({}, null)).get('cursor')).toBeNull()
    expect(new URLSearchParams(auditQuery({}, 'abc', 25)).get('cursor')).toBe('abc')
    expect(new URLSearchParams(auditQuery({}, 'abc', 25)).get('limit')).toBe('25')
  })

  it('encodes time and secret scopes', () => {
    const params = new URLSearchParams(
      auditQuery({ from: '2026-11-01T00:00:00Z', secret: 'payments/database' }),
    )
    expect(params.get('from')).toBe('2026-11-01T00:00:00Z')
    expect(params.get('secret')).toBe('payments/database')
  })
})

describe('rfc3339', () => {
  it('normalizes datetime-local values and rejects empty input', () => {
    expect(rfc3339('')).toBeUndefined()
    expect(rfc3339('2026-11-27T10:30')).toBe(new Date('2026-11-27T10:30').toISOString())
  })
})

describe('audit query prefilling', () => {
  it('reads scope filters from a deep-link query string', () => {
    const draft = auditDraftFromQuery('?project=payments&env=prod&secret=database&caller=alice')
    expect(draft).toMatchObject({
      project: 'payments',
      env: 'prod',
      secret: 'database',
      caller: 'alice',
      from: '',
      to: '',
    })
    expect(auditFiltersFromDraft(draft)).toEqual({
      op: '',
      decision: '',
      caller: 'alice',
      project: 'payments',
      env: 'prod',
      secret: 'database',
      from: undefined,
      to: undefined,
    })
  })
})

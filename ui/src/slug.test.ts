import { describe, expect, it } from 'vitest'
import { isValidSlug, slugify, suggestSlug } from './slug'

describe('slug helpers', () => {
  it('generates transliterated slugs from free-form names', () => {
    expect(slugify('База данных Production', 'secret')).toBe('baza-dannykh-production')
    expect(slugify('  Café 🚀 v2  ', 'env')).toBe('cafe-v2')
    expect(slugify('!!!', 'project')).toBe('project')
    expect(slugify('Очень длинное имя '.repeat(20), 'env').length).toBeLessThanOrEqual(63)
  })

  it('validates per-kind slug patterns', () => {
    expect(isValidSlug('payments', 'project')).toBe(true)
    expect(isValidSlug('payments_prod', 'project')).toBe(false)
    expect(isValidSlug('payments_prod', 'secret')).toBe(true)
    expect(isValidSlug('Bad', 'secret')).toBe(false)
    expect(isValidSlug('a'.repeat(129), 'secret')).toBe(false)
  })

  it('suggests available slug suffixes', () => {
    expect(suggestSlug('database', [], 'secret')).toBe('database')
    expect(suggestSlug('database', ['database'], 'secret')).toBe('database-2')
    expect(suggestSlug('database', ['database', 'database-2'], 'secret')).toBe('database-3')
    expect(suggestSlug('a'.repeat(128), ['a'.repeat(128)], 'secret').length).toBeLessThanOrEqual(128)
  })
})

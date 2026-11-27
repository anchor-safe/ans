import { describe, expect, it } from 'vitest'
import { expiresSoon, expiryLabel, initials, plural, relativeTime } from './format'

const now = new Date(2026, 10, 26, 12, 0, 0)

function ago(millis: number): string {
  return new Date(now.getTime() - millis).toISOString()
}

describe('plural', () => {
  it('uses the singular only for one', () => {
    expect(plural(1, 'secret', 'secrets')).toBe('1 secret')
  })

  it('uses the plural for zero and many', () => {
    expect(plural(0, 'secret', 'secrets')).toBe('0 secrets')
    expect(plural(3, 'secret', 'secrets')).toBe('3 secrets')
  })
})

describe('initials', () => {
  it('uses up to two words', () => {
    expect(initials('Maya Chen')).toBe('MC')
    expect(initials('deploy bot extra')).toBe('DB')
  })

  it('handles a single word', () => {
    expect(initials('root')).toBe('R')
  })

  it('falls back for an empty name', () => {
    expect(initials('   ')).toBe('·')
  })
})

describe('relativeTime', () => {
  it('returns a dash for empty or invalid values', () => {
    expect(relativeTime('', now)).toBe('—')
    expect(relativeTime('not-a-date', now)).toBe('—')
  })

  it('returns just now under a minute and for clock skew', () => {
    expect(relativeTime(ago(30_000), now)).toBe('just now')
    expect(relativeTime(ago(-60_000), now)).toBe('just now')
  })

  it('formats minutes and hours', () => {
    expect(relativeTime(ago(5 * 60_000), now)).toBe('5m ago')
    expect(relativeTime(ago(2 * 60 * 60_000), now)).toBe('2h ago')
  })

  it('formats yesterday and recent days', () => {
    expect(relativeTime(ago(25 * 60 * 60_000), now)).toBe('yesterday')
    expect(relativeTime(ago(3 * 24 * 60 * 60_000), now)).toBe('3d ago')
  })

  it('falls back to a short date after a week', () => {
    expect(relativeTime(new Date(2026, 2, 4, 9, 0, 0).toISOString(), now)).toBe('Mar 4')
    expect(relativeTime(new Date(2024, 2, 4, 9, 0, 0).toISOString(), now)).toBe('Mar 4, 2024')
  })
})

describe('expiryLabel', () => {
  it('marks a null expiry as never', () => {
    expect(expiryLabel(null, false, now)).toBe('Never expires')
  })

  it('labels future and past expiries', () => {
    expect(expiryLabel(new Date(2026, 11, 1, 12, 0, 0).toISOString(), false, now)).toBe('Expires Dec 1, 2026')
    expect(expiryLabel(new Date(2026, 9, 1, 12, 0, 0).toISOString(), true, now)).toBe('Expired Oct 1, 2026')
  })

  it('treats the expiry instant as expired and rejects invalid dates', () => {
    expect(expiryLabel(now.toISOString(), false, now)).toBe('Expired Nov 26, 2026')
    expect(expiryLabel('not-a-date', false, now)).toBe('Unknown expiry')
  })
})

describe('expiresSoon', () => {
  it('is true only inside the warning window', () => {
    expect(expiresSoon(new Date(now.getTime() + 3 * 24 * 60 * 60_000).toISOString(), now)).toBe(true)
    expect(expiresSoon(new Date(now.getTime() + 30 * 24 * 60 * 60_000).toISOString(), now)).toBe(false)
    expect(expiresSoon(null, now)).toBe(false)
    expect(expiresSoon('not-a-date', now)).toBe(false)
  })
})

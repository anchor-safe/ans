import { beforeEach, describe, expect, it } from 'vitest'
import { clearToken, getToken, isAuthenticated, setToken } from './auth'

describe('token session', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('returns an empty string when no token is stored', () => {
    expect(getToken()).toBe('')
    expect(isAuthenticated()).toBe(false)
  })

  it('trims surrounding whitespace on write and read', () => {
    setToken('  ans_abc\n')
    expect(getToken()).toBe('ans_abc')
    expect(isAuthenticated()).toBe(true)
  })

  it('clears the token', () => {
    setToken('ans_abc')
    clearToken()
    expect(getToken()).toBe('')
    expect(isAuthenticated()).toBe(false)
  })

  it('stores the token only in session storage', () => {
    setToken('ans_abc')
    expect(sessionStorage.getItem('ans.token')).toBe('ans_abc')
    expect(localStorage.length).toBe(0)
  })
})

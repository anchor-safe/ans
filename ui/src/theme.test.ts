import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { applyTheme, currentTheme, initTheme, savedTheme, toggleTheme } from './theme'

function mockSystem(dark: boolean): void {
  vi.stubGlobal(
    'matchMedia',
    vi.fn().mockImplementation((query: string) => ({
      matches: dark && query.includes('dark'),
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  )
}

describe('theme store', () => {
  beforeEach(() => {
    window.localStorage.clear()
    delete document.documentElement.dataset.theme
    document.documentElement.style.colorScheme = ''
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    window.localStorage.clear()
  })

  it('follows the system preference without a saved choice', () => {
    mockSystem(true)
    expect(savedTheme()).toBeNull()
    expect(currentTheme()).toBe('dark')
  })

  it('lets a saved choice win over the system preference', () => {
    mockSystem(true)
    window.localStorage.setItem('ans.theme', 'light')
    expect(currentTheme()).toBe('light')
  })

  it('ignores invalid saved values', () => {
    mockSystem(false)
    window.localStorage.setItem('ans.theme', 'sepia')
    expect(savedTheme()).toBeNull()
    expect(currentTheme()).toBe('light')
  })

  it('applies and persists a toggle', () => {
    mockSystem(false)
    applyTheme('light', false)
    expect(document.documentElement.dataset.theme).toBe('light')

    toggleTheme()

    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')
    expect(window.localStorage.getItem('ans.theme')).toBe('dark')
  })

  it('applies the saved theme on init', () => {
    mockSystem(false)
    window.localStorage.setItem('ans.theme', 'dark')
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')
  })
})

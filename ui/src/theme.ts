import { useSyncExternalStore } from 'react'

export type Theme = 'light' | 'dark'

const STORAGE_KEY = 'ans.theme'
const listeners = new Set<() => void>()

function systemTheme(): Theme {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  }
  return 'light'
}

export function savedTheme(): Theme | null {
  try {
    const value = window.localStorage.getItem(STORAGE_KEY)
    return value === 'light' || value === 'dark' ? value : null
  } catch {
    return null
  }
}

export function currentTheme(): Theme {
  return savedTheme() ?? systemTheme()
}

export function applyTheme(theme: Theme, persist = true): void {
  document.documentElement.dataset.theme = theme
  document.documentElement.style.colorScheme = theme
  if (persist) {
    try {
      window.localStorage.setItem(STORAGE_KEY, theme)
    } catch {
      // Storage can be unavailable; the in-memory DOM attribute still applies.
    }
  }
  for (const listener of Array.from(listeners)) {
    listener()
  }
}

// initTheme runs before React renders so the first paint uses the saved theme.
export function initTheme(): void {
  const theme = currentTheme()
  document.documentElement.dataset.theme = theme
  document.documentElement.style.colorScheme = theme
}

export function toggleTheme(): void {
  applyTheme(currentTheme() === 'dark' ? 'light' : 'dark')
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function useTheme(): Theme {
  return useSyncExternalStore(subscribe, currentTheme, () => 'light')
}

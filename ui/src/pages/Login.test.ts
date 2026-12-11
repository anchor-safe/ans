import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api'
import { clearToken, getToken } from '../auth'
import Login from './Login'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

function setValue(element: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
}

describe('Login methods', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    clearToken()
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'authMethods').mockResolvedValue({ methods: ['token', 'password'] })
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
    clearToken()
  })

  it('offers token and password tabs when password login is enabled', async () => {
    await act(async () => {
      root?.render(createElement(MemoryRouter, null, createElement(Login)))
    })
    await flush()

    expect(document.body.textContent).toContain('Token')
    expect(document.body.textContent).toContain('Login')
  })

  it('signs in with username and password', async () => {
    vi.spyOn(api, 'login').mockResolvedValue({
      token: 'ans_session_token_123',
      expires_at: '2026-12-12T00:00:00Z',
      must_change_password: false,
      user: {
        id: 'u1',
        username: 'alice',
        identity_id: 'id-1',
        disabled: false,
        must_change_password: false,
        locked: false,
        source: 'local',
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
      identity: {
        id: 'id-1',
        name: 'alice',
        kind: 'user',
        admin: false,
        bindings: {},
        created_at: '2026-12-11T00:00:00Z',
        expires_at: null,
        expired: false,
      },
    })
    await act(async () => {
      root?.render(createElement(MemoryRouter, null, createElement(Login)))
    })
    await flush()

    const loginTab = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === 'Login',
    )
    if (loginTab === undefined) {
      throw new Error('Login tab not found')
    }
    await act(async () => loginTab.click())

    const username = document.getElementById('username')
    const password = document.getElementById('password')
    if (!(username instanceof HTMLInputElement) || !(password instanceof HTMLInputElement)) {
      throw new Error('password inputs not found')
    }
    await act(async () => {
      setValue(username, 'alice')
      setValue(password, 'temporary-password')
    })
    const form = username.closest('form')
    if (!(form instanceof HTMLFormElement)) {
      throw new Error('login form not found')
    }
    await act(async () => {
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })
    expect(api.login).toHaveBeenCalledWith('alice', 'temporary-password')
    expect(getToken()).toBe('ans_session_token_123')
  })
})

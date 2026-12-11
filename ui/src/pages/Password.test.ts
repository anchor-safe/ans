import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api'
import { clearToken, getToken, setToken } from '../auth'
import Password from './Password'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function setValue(element: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
}

describe('Password change', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    clearToken()
    setToken('ans_current_token')
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
    clearToken()
  })

  it('rejects a short password before calling the API', async () => {
    const change = vi.spyOn(api, 'changePassword')
    await act(async () => {
      root?.render(createElement(MemoryRouter, null, createElement(Password)))
    })
    const current = document.getElementById('current-password')
    const next = document.getElementById('new-password')
    const confirm = document.getElementById('confirm-password')
    if (
      !(current instanceof HTMLInputElement) ||
      !(next instanceof HTMLInputElement) ||
      !(confirm instanceof HTMLInputElement)
    ) {
      throw new Error('password inputs not found')
    }
    await act(async () => {
      setValue(current, 'temporary-password')
      setValue(next, 'short')
      setValue(confirm, 'short')
    })
    const form = current.closest('form')
    if (!(form instanceof HTMLFormElement)) {
      throw new Error('password form not found')
    }
    await act(async () => {
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })
    expect(document.body.textContent).toContain('Use at least 12 characters.')
    expect(change).not.toHaveBeenCalled()
  })

  it('stores the fresh session token after a change', async () => {
    vi.spyOn(api, 'changePassword').mockResolvedValue({
      token: 'ans_new_session_token',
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
      root?.render(createElement(MemoryRouter, null, createElement(Password)))
    })
    const current = document.getElementById('current-password')
    const next = document.getElementById('new-password')
    const confirm = document.getElementById('confirm-password')
    if (
      !(current instanceof HTMLInputElement) ||
      !(next instanceof HTMLInputElement) ||
      !(confirm instanceof HTMLInputElement)
    ) {
      throw new Error('password inputs not found')
    }
    await act(async () => {
      setValue(current, 'temporary-password')
      setValue(next, 'a-new-long-password')
      setValue(confirm, 'a-new-long-password')
    })
    const form = current.closest('form')
    if (!(form instanceof HTMLFormElement)) {
      throw new Error('password form not found')
    }
    await act(async () => {
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })
    expect(api.changePassword).toHaveBeenCalledWith('temporary-password', 'a-new-long-password')
    expect(getToken()).toBe('ans_new_session_token')
  })
})

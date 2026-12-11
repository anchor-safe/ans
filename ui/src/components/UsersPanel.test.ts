import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api'
import UsersPanel from './UsersPanel'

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

describe('Users panel', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'users').mockResolvedValue([])
    vi.spyOn(api, 'identities').mockResolvedValue([])
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('creates a user and shows the temporary password once', async () => {
    vi.spyOn(api, 'createUser').mockResolvedValue({
      user: {
        id: 'u1',
        username: 'alice',
        identity_id: 'id-1',
        disabled: false,
        must_change_password: true,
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
      temporary_password: 'temp-password-123456',
      must_change_password: true,
    })

    await act(async () => {
      root?.render(createElement(UsersPanel))
    })
    await flush()

    const open = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === 'New user',
    )
    if (open === undefined) {
      throw new Error('New user button not found')
    }
    await act(async () => open.click())

    const username = document.getElementById('user-username')
    if (!(username instanceof HTMLInputElement)) {
      throw new Error('username input not found')
    }
    await act(async () => setValue(username, 'alice'))
    const form = document.getElementById('user-form')
    if (!(form instanceof HTMLFormElement)) {
      throw new Error('user form not found')
    }
    await act(async () => {
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })
    expect(api.createUser).toHaveBeenCalledWith('alice', {
      identity: { name: 'alice', admin: false, default_viewer: false },
    })
    expect(document.body.textContent).toContain('temp-password-123456')
    expect(document.body.textContent).toContain('I handed it over')
  })
})

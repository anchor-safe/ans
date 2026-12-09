import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type CreatedIdentity } from '../api'
import Access from './Access'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function setValue(element: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
}

const created: CreatedIdentity = {
  id: 'id-1',
  name: 'alice',
  admin: false,
  bindings: {},
  created_at: '2026-12-09T00:00:00Z',
  expires_at: null,
  expired: false,
  token: 'ans_created_token_123',
}

describe('Access identity creation', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'identities').mockResolvedValue([])
    vi.spyOn(api, 'projects').mockResolvedValue([])
    vi.spyOn(api, 'createIdentity').mockResolvedValue(created)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('shows the token after create identity', async () => {
    await act(async () => {
      root?.render(createElement(Access))
    })

    const open = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === 'New identity',
    )
    if (open === undefined) {
      throw new Error('New identity button not found')
    }
    await act(async () => open.click())

    const name = document.getElementById('identity-name')
    if (!(name instanceof HTMLInputElement)) {
      throw new Error('identity name input not found')
    }
    await act(async () => setValue(name, 'alice'))

    const form = document.getElementById('identity-form')
    if (!(form instanceof HTMLFormElement)) {
      throw new Error('identity form not found')
    }
    await act(async () => {
      form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    })

    expect(api.createIdentity).toHaveBeenCalledWith('alice', false, false, {}, undefined)
    expect(document.body.textContent).toContain('ans_created_token_123')
    expect(document.body.textContent).toContain('I stored it')
  })
})

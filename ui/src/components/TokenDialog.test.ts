import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CreatedIdentity } from '../api'
import TokenDialog from './TokenDialog'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const identity: CreatedIdentity = {
  id: 'id-1',
  name: 'alice',
  admin: false,
  bindings: {},
  created_at: '2026-12-09T00:00:00Z',
  expires_at: null,
  expired: false,
  token: 'ans_token_value_123',
}

function button(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.textContent?.trim() === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

describe('TokenDialog', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    root = createRoot(document.createElement('div'))
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
  })

  it('renders the token and requires acknowledgement', async () => {
    const onClose = vi.fn()
    await act(async () => {
      root?.render(createElement(TokenDialog, { identity, onClose }))
    })
    expect(document.body.textContent).toContain('ans_token_value_123')
    expect(document.body.textContent).toContain('I stored it')
    expect(document.querySelector('button[aria-label="Close"]')).toBeNull()
    await act(async () => button('I stored it').click())
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('ignores a backdrop click', async () => {
    const onClose = vi.fn()
    await act(async () => {
      root?.render(createElement(TokenDialog, { identity, onClose }))
    })
    const overlay = document.body.querySelector<HTMLElement>('.fixed.inset-0')
    if (overlay === null) {
      throw new Error('dialog overlay not found')
    }
    await act(async () => {
      overlay.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    })
    expect(onClose).not.toHaveBeenCalled()
  })
})

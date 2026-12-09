import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import JsonFieldEditor from './JsonFieldEditor'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function setValue(element: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const prototype = element instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  const setter = Object.getOwnPropertyDescriptor(prototype, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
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

describe('JsonFieldEditor', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    root = createRoot(document.createElement('div'))
    document.body.innerHTML = ''
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
  })

  it('applies a string edit from the tree', async () => {
    const onApply = vi.fn()
    await act(async () => {
      root?.render(createElement(JsonFieldEditor, { open: true, field: 'jw', value: '{"user":"admin"}', onApply, onClose: vi.fn() }))
    })
    const input = document.querySelector<HTMLInputElement>('input[aria-label="String value"]')
    if (input === null) {
      throw new Error('string input not found')
    }
    await act(async () => setValue(input, 'root'))
    await act(async () => button('Apply').click())
    expect(onApply).toHaveBeenCalledWith('{"user":"root"}')
  })

  it('adds a key from the tree', async () => {
    const onApply = vi.fn()
    await act(async () => {
      root?.render(createElement(JsonFieldEditor, { open: true, field: 'jw', value: '{"user":"admin"}', onApply, onClose: vi.fn() }))
    })
    await act(async () => button('Add key').click())
    await act(async () => button('Apply').click())
    expect(onApply).toHaveBeenCalledWith('{"user":"admin","key":""}')
  })

  it('blocks invalid raw JSON and applies valid raw JSON', async () => {
    const onApply = vi.fn()
    await act(async () => {
      root?.render(createElement(JsonFieldEditor, { open: true, field: 'jw', value: '{"user":"admin"}', onApply, onClose: vi.fn() }))
    })
    await act(async () => button('Raw').click())
    const textarea = document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Raw JSON"]')
    if (textarea === null) {
      throw new Error('raw textarea not found')
    }
    await act(async () => setValue(textarea, '{bad'))
    expect(button('Apply').disabled).toBe(true)
    await act(async () => setValue(textarea, '{"a":1}'))
    expect(button('Apply').disabled).toBe(false)
    await act(async () => button('Apply').click())
    expect(onApply).toHaveBeenCalledWith('{"a":1}')
  })
})

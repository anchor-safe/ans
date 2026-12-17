import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SecretForm from './SecretForm'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(input, value)
  input.dispatchEvent(new Event('input', { bubbles: true }))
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

describe('SecretForm unsaved changes', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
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
  })

  async function render(onCancel = vi.fn()) {
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          null,
          createElement(SecretForm, {
            project: 'payments',
            env: 'prod',
            secret: 'database',
            revision: 3,
            initialFields: { user: 'app' },
            onSaved: vi.fn(),
            onCancel,
          }),
        ),
      )
    })
    await flush()
    return onCancel
  }

  it('cancels immediately when clean and confirms when dirty', async () => {
    const onCancel = await render()
    await act(async () => {
      button('Cancel').click()
    })
    expect(onCancel).toHaveBeenCalledTimes(1)

    const input = document.querySelector<HTMLInputElement>('#field-value-0')
    if (input === null) {
      throw new Error('field value input not found')
    }
    await act(async () => {
      setInputValue(input, 'changed')
    })
    await flush()
    await act(async () => {
      button('Cancel').click()
    })
    expect(document.body.textContent).toContain('Discard unsaved changes?')
    expect(onCancel).toHaveBeenCalledTimes(1)
    await act(async () => {
      button('Discard changes').click()
    })
    expect(onCancel).toHaveBeenCalledTimes(2)
  })

  it('guards browser unload and internal navigation when dirty', async () => {
    await render()
    const cleanUnload = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(cleanUnload)
    expect(cleanUnload.defaultPrevented).toBe(false)

    const input = document.querySelector<HTMLInputElement>('#field-value-0')
    if (input === null) {
      throw new Error('field value input not found')
    }
    await act(async () => {
      setInputValue(input, 'changed')
    })
    await flush()

    const dirtyUnload = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(dirtyUnload)
    expect(dirtyUnload.defaultPrevented).toBe(true)

    const link = document.createElement('a')
    link.href = '/projects/other'
    link.textContent = 'other'
    document.body.appendChild(link)
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const click = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 })
    link.dispatchEvent(click)
    expect(confirm).toHaveBeenCalledWith('Discard unsaved changes?')
    expect(click.defaultPrevented).toBe(true)
    link.remove()
  })
})

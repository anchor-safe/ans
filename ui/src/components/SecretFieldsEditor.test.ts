import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SecretFieldsEditor from './SecretFieldsEditor'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('SecretFieldsEditor import', () => {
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

  async function render(onChange: (fields: Record<string, string> | null) => void = vi.fn()) {
    await act(async () => {
      root?.render(createElement(SecretFieldsEditor, { initialFields: { user: 'app' }, onChange }))
    })
    await flush()
    return onChange
  }

  async function importFile(name: string, text: string) {
    const input = document.querySelector<HTMLInputElement>('input[aria-label="Import secret file"]')
    if (input === null) {
      throw new Error('file input not found')
    }
    Object.defineProperty(input, 'files', {
      configurable: true,
      value: [{ name, text: async () => text }],
    })
    await act(async () => {
      input.dispatchEvent(new Event('change', { bubbles: true }))
    })
    await flush()
  }

  it('imports .env and JSON files into the draft', async () => {
    const onChange = await render()
    await importFile('app.env', '# comment\nDB_USER=db\nDB_PASSWORD="p@ss w0rd"\n')
    expect(onChange).toHaveBeenLastCalledWith({ DB_USER: 'db', DB_PASSWORD: 'p@ss w0rd' })
    expect(document.querySelector<HTMLInputElement>('#field-key-0')?.value).toBe('DB_PASSWORD')

    await importFile('secret.json', '{"user":"app","nested":{"a":1}}')
    expect(onChange).toHaveBeenLastCalledWith({ user: 'app', nested: '{"a":1}' })
  })

  it('shows an import error without replacing fields', async () => {
    const onChange = await render()
    await importFile('bad.env', 'not a valid line')
    expect(document.body.textContent).toContain('invalid_import')
    expect(document.body.textContent).toContain('expected KEY=value')
    expect(onChange).toHaveBeenLastCalledWith({ user: 'app' })
  })
})

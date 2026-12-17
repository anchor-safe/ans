import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, type Secret, type SecretField, type SecretSummary } from '../api'
import { SecretDetail } from './SecretDetail'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const summary: SecretSummary = {
  revision: 3,
  updated_at: '2026-12-17T00:00:00Z',
  fields: ['password', 'user'],
}

const secretData: Secret = {
  project: 'payments',
  env: 'prod',
  secret: 'database',
  revision: 3,
  project_revision: 5,
  fields: {
    user: 'app',
    password: 'p@ss w0rd/42',
  },
}

function fieldData(field: string, value: string): SecretField {
  return {
    project: 'payments',
    env: 'prod',
    secret: 'database',
    field,
    value,
    revision: 3,
    project_revision: 5,
  }
}

function button(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.getAttribute('aria-label') === label || candidate.textContent?.trim() === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('SecretDetail clipboard actions', () => {
  let root: ReturnType<typeof createRoot> | null = null
  let writeText: ReturnType<typeof vi.fn>

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    writeText = vi.fn().mockResolvedValue(undefined)
    vi.spyOn(api, 'secretRefs').mockResolvedValue([])
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: undefined,
    })
    vi.restoreAllMocks()
  })

  async function render(secret = 'database', role: 'viewer' | 'editor' | 'admin' = 'viewer') {
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          null,
          createElement(SecretDetail, {
            project: 'payments',
            env: 'prod',
            secret,
            summary,
            role,
            onChanged: vi.fn(),
            onDeleted: vi.fn(),
          }),
        ),
      )
    })
    await flush()
  }

  it('copies one masked field without revealing or fetching the whole secret', async () => {
    const field = vi.spyOn(api, 'field').mockResolvedValue(fieldData('password', 'p@ss w0rd/42'))
    const secret = vi.spyOn(api, 'secret').mockResolvedValue(secretData)
    await render()

    expect(document.body.textContent).toContain('••••••••')
    await act(async () => {
      button('Copy password').click()
    })
    await flush()

    expect(field).toHaveBeenCalledWith('payments', 'prod', 'database', 'password')
    expect(secret).not.toHaveBeenCalled()
    expect(writeText).toHaveBeenCalledWith('p@ss w0rd/42')
    expect(document.body.textContent).toContain('Copied password.')
    expect(document.body.textContent).toContain('••••••••')
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
    expect(document.body.textContent).not.toContain('Copied secret as JSON.')
  })

  it('copies the whole secret as JSON while keeping values masked', async () => {
    const secret = vi.spyOn(api, 'secret').mockResolvedValue(secretData)
    await render()

    await act(async () => {
      button('Copy').click()
    })
    await act(async () => {
      button('Copy JSON').click()
    })
    await flush()

    expect(secret).toHaveBeenCalledWith('payments', 'prod', 'database')
    expect(writeText).toHaveBeenCalledWith(JSON.stringify(secretData.fields, null, 2))
    expect(document.body.textContent).toContain('Copied secret as JSON.')
    expect(document.body.textContent).toContain('••••••••')
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
    expect(document.body.textContent).not.toContain('app')
    expect(button('Reveal')).toBeTruthy()
  })

  it('shows a value-free error when the field request fails', async () => {
    vi.spyOn(api, 'field').mockRejectedValue(new ApiError(403, 'forbidden', 'no binding'))
    await render()

    await act(async () => {
      button('Copy password').click()
    })
    await flush()

    expect(writeText).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain('forbidden')
    expect(document.body.textContent).toContain('You do not have access')
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
    expect(document.body.textContent).not.toContain('Copied password.')
  })

  it('shows a clipboard error when writing is denied', async () => {
    vi.spyOn(api, 'secret').mockResolvedValue(secretData)
    writeText.mockRejectedValue(new Error('denied'))
    await render()

    await act(async () => {
      button('Copy').click()
    })
    await act(async () => {
      button('Copy JSON').click()
    })
    await flush()

    expect(writeText).toHaveBeenCalled()
    expect(document.body.textContent).toContain('Copy failed.')
    expect(document.body.textContent).toContain('••••••••')
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
    expect(document.body.textContent).not.toContain('Copied secret as JSON.')
  })

  it('ignores a pending field response after the secret selection changes', async () => {
    let resolveField: ((value: SecretField) => void) | undefined
    const pending = new Promise<SecretField>((resolve) => {
      resolveField = resolve
    })
    vi.spyOn(api, 'field').mockReturnValue(pending)
    await render()

    await act(async () => {
      button('Copy password').click()
    })
    await render('other')
    await act(async () => {
      resolveField?.(fieldData('password', 'p@ss w0rd/42'))
    })
    await flush()

    expect(writeText).not.toHaveBeenCalled()
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
  })

  it('lets a newer copy supersede an earlier pending copy', async () => {
    const pending: Record<string, (value: SecretField) => void> = {}
    vi.spyOn(api, 'field').mockImplementation(
      (_project, _env, _secret, field) =>
        new Promise<SecretField>((resolve) => {
          pending[field] = resolve
        }),
    )
    await render()

    await act(async () => {
      button('Copy user').click()
    })
    await act(async () => {
      button('Copy password').click()
    })
    await act(async () => {
      pending.user?.(fieldData('user', 'app'))
    })
    await flush()
    expect(writeText).not.toHaveBeenCalled()

    await act(async () => {
      pending.password?.(fieldData('password', 'p@ss w0rd/42'))
    })
    await flush()

    expect(writeText).toHaveBeenCalledTimes(1)
    expect(writeText).toHaveBeenCalledWith('p@ss w0rd/42')
    expect(document.body.textContent).toContain('Copied password.')
  })

  it('copies field references and the secret path without an API call', async () => {
    const field = vi.spyOn(api, 'field').mockResolvedValue(fieldData('password', 'p@ss w0rd/42'))
    const secret = vi.spyOn(api, 'secret').mockResolvedValue(secretData)
    await render()

    await act(async () => {
      button('Copy password reference').click()
    })
    await flush()
    expect(writeText).toHaveBeenLastCalledWith('<ans:payments/prod/database#password>')
    expect(document.body.textContent).toContain('Copied reference for password.')
    expect(document.body.textContent).toContain('••••••••')

    await act(async () => {
      button('Copy secret path').click()
    })
    await flush()
    expect(writeText).toHaveBeenLastCalledWith('payments/prod/database')
    expect(document.body.textContent).toContain('Copied secret path.')
    expect(field).not.toHaveBeenCalled()
    expect(secret).not.toHaveBeenCalled()
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
  })

  it('copies .env and YAML formats while keeping values masked', async () => {
    vi.spyOn(api, 'secret').mockResolvedValue(secretData)
    await render()

    await act(async () => {
      button('Copy').click()
    })
    await act(async () => {
      button('Copy .env').click()
    })
    await flush()
    expect(writeText).toHaveBeenLastCalledWith('password="p@ss w0rd/42"\nuser="app"\n')
    expect(document.body.textContent).toContain('Copied secret as .env.')
    expect(document.body.textContent).toContain('••••••••')

    await act(async () => {
      button('Copy').click()
    })
    await act(async () => {
      button('Copy YAML').click()
    })
    await flush()
    expect(writeText).toHaveBeenLastCalledWith('password: "p@ss w0rd/42"\nuser: "app"\n')
    expect(document.body.textContent).toContain('Copied secret as YAML.')
    expect(document.body.textContent).not.toContain('p@ss w0rd/42')
  })

  it('shows the prefilled audit history link only to admins', async () => {
    await render('database', 'viewer')
    expect(document.body.querySelector('a[href^="/audit?"]')).toBeNull()
    await act(async () => {
      root?.unmount()
    })
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    await render('database', 'admin')
    const link = document.body.querySelector<HTMLAnchorElement>('a[href^="/audit?"]')
    expect(link).not.toBeNull()
    expect(link?.textContent).toContain('Audit history')
    const params = new URLSearchParams(link?.getAttribute('href')?.split('?')[1] ?? '')
    expect(params.get('project')).toBe('payments')
    expect(params.get('env')).toBe('prod')
    expect(params.get('secret')).toBe('database')
  })
})

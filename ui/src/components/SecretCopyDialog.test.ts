import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api } from '../api'
import SecretCopyDialog from './SecretCopyDialog'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function button(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.textContent?.trim() === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

describe('SecretCopyDialog', () => {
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

  async function render(onCopied = vi.fn(), onClose = vi.fn()) {
    await act(async () => {
      root?.render(
        createElement(SecretCopyDialog, {
          open: true,
          project: 'payments',
          env: 'dev',
          secret: 'database',
          envNames: ['dev', 'prod'],
          onCopied,
          onClose,
        }),
      )
    })
    return { onCopied, onClose }
  }

  it('copies a secret to the selected environment and reports success', async () => {
    const copy = vi.spyOn(api, 'copySecret').mockResolvedValue({
      project: 'payments',
      env: 'prod',
      secret: 'database',
      revision: 1,
      project_revision: 9,
    })
    const { onCopied, onClose } = await render()
    expect(document.querySelector<HTMLSelectElement>('#copy-target-env')?.value).toBe('prod')
    expect(document.querySelector<HTMLInputElement>('#copy-target-secret')?.value).toBe('database')

    await act(async () => {
      button('Copy secret').click()
    })

    expect(copy).toHaveBeenCalledWith('payments', 'dev', 'database', 'prod', 'database', false)
    expect(onCopied).toHaveBeenCalledWith({
      project: 'payments',
      env: 'prod',
      secret: 'database',
      revision: 1,
      project_revision: 9,
    })
    expect(onClose).toHaveBeenCalled()
  })

  it('handles a target conflict and retries with overwrite enabled', async () => {
    const copy = vi
      .spyOn(api, 'copySecret')
      .mockRejectedValueOnce(new ApiError(409, 'secret_exists', 'target secret already exists'))
      .mockResolvedValueOnce({
        project: 'payments',
        env: 'prod',
        secret: 'database',
        revision: 2,
        project_revision: 10,
      })
    const { onCopied } = await render()

    await act(async () => {
      button('Copy secret').click()
    })
    expect(document.body.textContent).toContain('secret_exists')
    expect(document.body.textContent).toContain('The target secret already exists.')
    expect(onCopied).not.toHaveBeenCalled()

    const overwrite = document.querySelector<HTMLInputElement>('input[type="checkbox"]')
    if (overwrite === null) {
      throw new Error('overwrite checkbox not found')
    }
    await act(async () => {
      overwrite.click()
    })
    await act(async () => {
      button('Copy secret').click()
    })
    expect(copy).toHaveBeenLastCalledWith('payments', 'dev', 'database', 'prod', 'database', true)
    expect(onCopied).toHaveBeenCalled()
  })
})

import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api } from '../api'
import SecretUsage from './SecretUsage'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('SecretUsage', () => {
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

  async function render() {
    await act(async () => {
      root?.render(createElement(SecretUsage, { project: 'payments', env: 'prod', secret: 'database' }))
    })
    await flush()
  }

  it('lists usage kind, location, owner, registrar and fields', async () => {
    vi.spyOn(api, 'secretRefs').mockResolvedValue([
      {
        kind: 'ansible',
        namespace: 'prod',
        name: 'db-prod',
        source_repo: 'infra/ansible',
        source_path: 'playbooks/db.yml',
        source_revision: 'main',
        owner: 'dba-team',
        registered_by: 'gitlab-ci',
        refs: ['payments/prod/database#user', 'payments/prod/database#password'],
      },
    ])
    await render()
    expect(api.secretRefs).toHaveBeenCalledWith('payments', 'prod', 'database')
    const text = document.body.textContent ?? ''
    expect(text).toContain('ansible')
    expect(text).toContain('prod/db-prod')
    expect(text).toContain('infra/ansible · playbooks/db.yml · main')
    expect(text).toContain('owner dba-team')
    expect(text).toContain('registered by gitlab-ci')
    expect(text).toContain('fields: password, user')
    expect(text).not.toContain('p@ss')
  })

  it('shows an empty state', async () => {
    vi.spyOn(api, 'secretRefs').mockResolvedValue([])
    await render()
    expect(document.body.textContent).toContain('No registered usages reference this secret.')
  })

  it('shows a value-free error state and retries', async () => {
    const spy = vi.spyOn(api, 'secretRefs').mockRejectedValue(new ApiError(503, 'not_ready', 'reference index is unavailable'))
    await render()
    expect(document.body.textContent).toContain('not_ready')
    expect(document.body.textContent).toContain('The cluster is temporarily unavailable.')
    spy.mockResolvedValue([])
    const retry = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === 'Retry',
    )
    if (retry === undefined) {
      throw new Error('retry button not found')
    }
    await act(async () => {
      retry.click()
    })
    await flush()
    expect(document.body.textContent).toContain('No registered usages reference this secret.')
  })
})

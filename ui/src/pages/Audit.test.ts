import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type AuditEvent } from '../api'
import Audit from './Audit'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

const event: AuditEvent = {
  id: 7,
  ts: '2026-12-17T00:00:00Z',
  op: 'secret_copy',
  caller: 'alice',
  decision: 'allow',
  project: 'payments',
  env: 'prod',
  secret: 'database',
  source_project: 'payments',
  source_env: 'dev',
  source_secret: 'database',
  fields: ['password'],
  revision: 2,
  duration_ms: 3,
}

describe('Audit page', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'audit').mockResolvedValue({
      events: [event],
      next_cursor: null,
      retention: { max_events: 1000, max_age: '30d' },
    })
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  async function render(path: string) {
    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: [path] }, createElement(Audit)))
    })
    await flush()
  }

  it('prefills filters from the URL query and requests the filtered log', async () => {
    await render('/audit?project=payments&env=prod&secret=database')
    const query = vi.mocked(api.audit).mock.calls[0][0]
    const params = new URLSearchParams(query)
    expect(params.get('project')).toBe('payments')
    expect(params.get('env')).toBe('prod')
    expect(params.get('secret')).toBe('database')
    expect(document.querySelector<HTMLInputElement>('#audit-project')?.value).toBe('payments')
    expect(document.querySelector<HTMLInputElement>('#audit-env')?.value).toBe('prod')
    expect(document.querySelector<HTMLInputElement>('#audit-secret')?.value).toBe('database')
  })

  it('shows the source scope in an audit event detail', async () => {
    await render('/audit')
    const eventButton = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find((item) =>
      item.textContent?.includes('secret_copy'),
    )
    if (eventButton === undefined) {
      throw new Error('audit event not found')
    }
    await act(async () => {
      eventButton.click()
    })
    expect(document.body.textContent).toContain('source scope')
    expect(document.body.textContent).toContain('payments/dev/database')
  })
})

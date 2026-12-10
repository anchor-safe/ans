import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api'
import Backups from './Backups'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('Backups retention', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'backupStatus').mockResolvedValue({
      enabled: true,
      bucket: 'ans-backups',
      prefix: 'ans-test',
      schedule: '0 2 * * *',
      running: false,
      retention: { max_snapshots: 30, max_age: '2160h0m0s', min_snapshots: 2, enabled: true },
      last: {
        started_at: '2026-12-10T15:31:00Z',
        finished_at: '2026-12-10T15:31:01Z',
        ok: true,
        size: 10033,
        sha256: 'abc',
        pruned: 2,
      },
    })
    vi.spyOn(api, 'backupList').mockResolvedValue([])
    vi.spyOn(api, 'keyEscrowStatus').mockResolvedValue({ enabled: false, running: false })
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('shows the policy and pruned count', async () => {
    await act(async () => {
      root?.render(createElement(Backups))
    })
    await flush()

    expect(document.body.textContent).toContain('30 snapshots')
    expect(document.body.textContent).toContain('2160h0m0s')
    expect(document.body.textContent).toContain('Keep at least 2')
    expect(document.body.textContent).toContain('Pruned 2 backups')
  })
})

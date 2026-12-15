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
    vi.spyOn(api, 'anchorageStatus').mockResolvedValue({ enabled: false })
    vi.spyOn(api, 'anchorageBackupList').mockResolvedValue([])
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

  it('shows Anchorage envelope backup status and objects', async () => {
    vi.mocked(api.anchorageStatus).mockResolvedValue({
      enabled: true,
      state: 'underway',
      initialized: true,
      version: 2,
      backup: { enabled: true, last_at: '2026-12-15T10:00:00Z' },
    })
    vi.mocked(api.anchorageBackupList).mockResolvedValue([
      { key: 'ans-prod/latest.json', size: 1200, last_modified: '2026-12-15T10:00:00Z' },
      { key: 'ans-prod/anchorage-20261215T100000Z.json', size: 1200, last_modified: '2026-12-15T10:00:00Z' },
    ])

    await act(async () => {
      root?.render(createElement(Backups))
    })
    await flush()

    expect(document.body.textContent).toContain('Anchorage envelope backup')
    expect(document.body.textContent).toContain('underway · v2')
    expect(document.body.textContent).toContain('ans-prod/latest.json')
    expect(document.body.textContent).toContain('2 objects')
    expect(document.body.textContent).toContain('Key escrow')
  })

  it('shows not configured when Anchorage backup is absent', async () => {
    vi.mocked(api.anchorageStatus).mockResolvedValue({
      enabled: true,
      state: 'moored',
      version: 1,
      backup: { enabled: false },
    })

    await act(async () => {
      root?.render(createElement(Backups))
    })
    await flush()

    expect(document.body.textContent).toContain('not configured')
    expect(document.body.textContent).toContain('Configure anchorage.backup')
    expect(document.body.textContent).toContain('Backup status')
  })

  it('keeps data backups visible when Anchorage status fails', async () => {
    vi.mocked(api.anchorageStatus).mockRejectedValue(new Error('anchorage unavailable'))

    await act(async () => {
      root?.render(createElement(Backups))
    })
    await flush()

    expect(document.body.textContent).toContain('30 snapshots')
    expect(document.body.textContent).toContain('Anchorage envelope backup')
    expect(document.body.textContent).toContain('Retry')
  })
})

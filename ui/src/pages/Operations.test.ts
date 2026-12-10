import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type ClusterStatus, type KeyStatus, type KeyEscrowStatus, type BackupStatus, type Me } from '../api'
import RequireAdmin from '../components/RequireAdmin'
import Operations from './Operations'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const cluster: ClusterStatus = {
  cluster_id: 'cluster-1',
  store_id: 'store-1',
  leader: 'node0',
  term: 7,
  applied_index: 42,
  members: [
    { id: 'node0', address: 'node0:8300', voter: true, leader: true },
    { id: 'node1', address: 'node1:8300', voter: true, leader: false },
    { id: 'node2', address: 'node2:8300', voter: true, leader: false },
  ],
}

const keys: KeyStatus = {
  primary_key_id: 222,
  key_ids: [111, 222],
  maintenance: false,
  rotation: { running: false, finished_at: '2026-12-10T18:00:00Z', projects: 1, reencrypted: 1 },
}

const backup: BackupStatus = {
  enabled: true,
  bucket: 'ans-backups',
  prefix: 'ans-test',
  schedule: '0 2 * * *',
  running: false,
  last: { started_at: '2026-12-10T02:00:00Z', finished_at: '2026-12-10T02:00:01Z', ok: true },
}

const escrow: KeyEscrowStatus = {
  enabled: false,
  running: false,
}

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('Crow’s Nest', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'clusterStatus').mockResolvedValue(cluster)
    vi.spyOn(api, 'keyStatus').mockResolvedValue(keys)
    vi.spyOn(api, 'readiness').mockResolvedValue({ status: 'ready', http: 200 })
    vi.spyOn(api, 'backupStatus').mockResolvedValue(backup)
    vi.spyOn(api, 'keyEscrowStatus').mockResolvedValue(escrow)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('shows cluster, keys and readiness facts', async () => {
    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: ['/operations'] }, createElement(Operations)))
    })
    await flush()

    expect(document.body.textContent).toContain('cluster assembled')
    expect(document.body.textContent).toContain('node0')
    expect(document.body.textContent).toContain('node1')
    expect(document.body.textContent).toContain('42')
    expect(document.body.textContent).toContain('222')
    expect(document.body.textContent).toContain('111, 222')
    expect(document.body.textContent).toContain('ready')
    expect(document.body.textContent).toContain('Open backups')
    expect(document.body.textContent).toContain('Open key escrow')
  })

  it('redirects a scoped user away from the admin page', async () => {
    const scoped: Me = { name: 'alice', root: false, admin: false, bindings: { payments: 'viewer' } }
    const shell = createElement(Outlet, { context: { me: scoped, loading: false, error: null } })
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          { initialEntries: ['/operations'] },
          createElement(
            Routes,
            null,
            createElement(
              Route,
              { element: shell },
              createElement(Route, { path: '/operations', element: createElement(RequireAdmin, null, createElement(Operations)) }),
              createElement(Route, { path: '/projects', element: createElement('div', null, 'project page') }),
            ),
          ),
        ),
      )
    })
    await flush()
    expect(document.body.textContent).toContain('project page')
    expect(document.body.textContent).not.toContain('Crow')
  })

  it('shows the readiness reason and a degraded cluster without a leader', async () => {
    vi.mocked(api.clusterStatus).mockResolvedValue({ ...cluster, leader: null })
    vi.mocked(api.readiness).mockResolvedValue({ status: 'not_ready', reason: 'key_mismatch', http: 503 })

    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: ['/operations'] }, createElement(Operations)))
    })
    await flush()

    expect(document.body.textContent).toContain('cluster degraded')
    expect(document.body.textContent).toContain('not ready')
    expect(document.body.textContent).toContain('key_mismatch')
  })
})

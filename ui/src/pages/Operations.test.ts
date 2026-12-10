import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type ClusterHealth, type ClusterStatus, type KeyStatus, type KeyEscrowStatus, type BackupStatus, type Me } from '../api'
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

const health: ClusterHealth = {
  checked_at: '2026-12-10T19:00:00Z',
  cluster_id: 'cluster-1',
  leader: 'node0',
  quorum: true,
  voters: 3,
  reachable: 3,
  ready: 3,
  leader_applied_index: 42,
  members: [
    {
      id: 'node0',
      api_url: 'http://node0:8080',
      reachable: true,
      ready: true,
      state: 'Leader',
      term: 7,
      last_log_index: 42,
      applied_index: 42,
      lag: 0,
      last_contact: '1ms',
    },
    {
      id: 'node1',
      api_url: 'http://node1:8080',
      reachable: true,
      ready: true,
      state: 'Follower',
      term: 7,
      last_log_index: 42,
      applied_index: 42,
      lag: 0,
      last_contact: '8ms',
    },
    {
      id: 'node2',
      api_url: 'http://node2:8080',
      reachable: true,
      ready: true,
      state: 'Follower',
      term: 7,
      last_log_index: 42,
      applied_index: 40,
      lag: 2,
      last_contact: 'never',
    },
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
    vi.spyOn(api, 'clusterHealth').mockResolvedValue(health)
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

  it('shows node health, quorum and lag', async () => {
    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: ['/operations'] }, createElement(Operations)))
    })
    await flush()

    expect(document.body.textContent).toContain('Node health')
    expect(document.body.textContent).toContain('quorum')
    expect(document.body.textContent).toContain('3/3 reachable')
    expect(document.body.textContent).toContain('http://node1:8080')
    expect(document.body.textContent).toContain('Follower')
    expect(document.body.textContent).toContain('8ms')
    expect(document.body.textContent).toContain('never')
  })

  it('marks an unreachable node and keeps the rest of the page', async () => {
    vi.mocked(api.clusterHealth).mockResolvedValue({
      ...health,
      reachable: 1,
      ready: 1,
      members: [
        health.members[0],
        { id: 'node1', api_url: 'http://node1:8080', reachable: false, ready: false, error: 'node is unreachable' },
        { id: 'node2', reachable: false, ready: false, error: 'api url is not configured for this member' },
      ],
    })

    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: ['/operations'] }, createElement(Operations)))
    })
    await flush()

    expect(document.body.textContent).toContain('1/3 reachable')
    expect(document.body.textContent).toContain('unreachable')
    expect(document.body.textContent).toContain('node is unreachable')
    expect(document.body.textContent).toContain('api url is not configured for this member')
    expect(document.body.textContent).toContain('cluster assembled')
    expect(document.body.textContent).toContain('222')
  })

  it('shows no quorum without hiding the health table', async () => {
    vi.mocked(api.clusterHealth).mockResolvedValue({ ...health, quorum: false, reachable: 1 })

    await act(async () => {
      root?.render(createElement(MemoryRouter, { initialEntries: ['/operations'] }, createElement(Operations)))
    })
    await flush()

    expect(document.body.textContent).toContain('no quorum')
    expect(document.body.textContent).toContain('Node health')
    expect(document.body.textContent).toContain('node2')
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

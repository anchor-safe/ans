import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type Me, type ProjectSummary } from '../api'
import Layout from './Layout'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const admin: Me = { name: 'root', root: true, admin: true, bindings: {} }

const projects: ProjectSummary[] = [
  {
    name: 'dev-app',
    revision: 1,
    env_count: 1,
    secret_count: 1,
    envs: [{ name: 'dev', secret_count: 1 }],
  },
  {
    name: 'nrd',
    revision: 4,
    env_count: 2,
    secret_count: 0,
    envs: [
      { name: 'dev', secret_count: 0 },
      { name: 'test', secret_count: 0 },
    ],
  },
]

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('project hierarchy in the sidebar', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    vi.spyOn(api, 'projects').mockResolvedValue(projects)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('expands the active project and toggles other projects', async () => {
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          { initialEntries: ['/projects/nrd/envs/dev'] },
          createElement(
            Routes,
            null,
            createElement(
              Route,
              { element: createElement(Layout) },
              createElement(Route, {
                path: '/projects/:project/envs/:env',
                element: createElement('div', null, 'workspace'),
              }),
            ),
          ),
        ),
      )
    })
    await flush()

    expect(document.body.querySelector('button[aria-label="Quick search"]')).not.toBeNull()
    expect(document.querySelector('a[href="/projects/nrd/envs/dev"]')).not.toBeNull()
    expect(document.querySelector('a[href="/projects/nrd/envs/test"]')).not.toBeNull()
    expect(document.querySelector('a[href="/projects/dev-app/envs/dev"]')).toBeNull()

    const expand = document.querySelector<HTMLButtonElement>('button[aria-label="Expand dev-app"]')
    expect(expand).not.toBeNull()
    await act(async () => expand?.click())
    await flush()

    expect(document.querySelector('a[href="/projects/dev-app/envs/dev"]')).not.toBeNull()
    expect(document.querySelector('button[aria-label="Collapse dev-app"]')).not.toBeNull()
  })
})

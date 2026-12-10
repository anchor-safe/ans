import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type Me, type Project as ProjectData } from '../api'
import { breadcrumbs } from '../components/Layout'
import Environment from './Environment'
import Project from './Project'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const admin: Me = { name: 'root', root: true, admin: true, bindings: {} }

const projectData: ProjectData = {
  project: 'nrd',
  revision: 4,
  envs: {
    dev: {
      description: 'Development',
      created_at: '2026-12-01T00:00:00Z',
      secrets: {
        main: {
          revision: 2,
          updated_at: '2026-12-10T00:00:00Z',
          fields: ['value'],
        },
      },
    },
    test: {
      description: '',
      created_at: '2026-12-02T00:00:00Z',
      secrets: {},
    },
  },
}

function Shell() {
  return createElement(Outlet, { context: { me: admin, loading: false, error: null } })
}

function tree(path: string) {
  return createElement(
    MemoryRouter,
    { initialEntries: [path] },
    createElement(
      Routes,
      null,
      createElement(
        Route,
        { element: createElement(Shell) },
        createElement(Route, { path: '/projects/:project', element: createElement(Project) }),
        createElement(Route, { path: '/projects/:project/envs/:env', element: createElement(Environment) }),
        createElement(Route, {
          path: '/projects/:project/envs/:env/secrets/:secret',
          element: createElement(Environment),
        }),
      ),
    ),
  )
}

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('environment navigation', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'project').mockResolvedValue(projectData)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('shows a project environment overview without the secret workspace', async () => {
    await act(async () => {
      root?.render(tree('/projects/nrd'))
    })
    await flush()

    expect(document.body.textContent).toContain('New environment')
    expect(document.body.textContent).toContain('Development')
    expect(document.body.textContent).toContain('1 secret')
    expect(document.body.textContent).not.toContain('New secret')
    expect(document.querySelector('a[href="/projects/nrd/envs/dev"]')).not.toBeNull()
    expect(document.querySelector('a[href="/projects/nrd/envs/test"]')).not.toBeNull()
    expect(document.querySelector('button[aria-label="Delete environment test"]')).not.toBeNull()
    expect(document.querySelector('button[aria-label="Delete environment dev"]')).toBeNull()
  })

  it('shows the environment workspace with its secrets and switcher', async () => {
    await act(async () => {
      root?.render(tree('/projects/nrd/envs/dev'))
    })
    await flush()

    expect(document.body.textContent).toContain('New secret')
    expect(document.body.textContent).toContain('main')
    expect(document.body.textContent).not.toContain('New environment')
    const switcher = document.querySelector<HTMLSelectElement>('select[aria-label="Switch environment"]')
    expect(switcher?.value).toBe('dev')
    expect(switcher?.options).toHaveLength(2)
  })

  it('reports a missing environment instead of falling back to another one', async () => {
    await act(async () => {
      root?.render(tree('/projects/nrd/envs/prod'))
    })
    await flush()

    expect(document.body.textContent).toContain('Environment not found')
    expect(document.body.textContent).toContain('Back to environments')
  })

  it('keeps project, environment and secret in the breadcrumb trail', () => {
    expect(breadcrumbs('/projects/nrd')).toEqual([
      { label: 'Projects', to: '/projects' },
      { label: 'nrd', to: '/projects/nrd' },
    ])
    expect(breadcrumbs('/projects/nrd/envs/test')).toEqual([
      { label: 'Projects', to: '/projects' },
      { label: 'nrd', to: '/projects/nrd' },
      { label: 'test', to: '/projects/nrd/envs/test' },
    ])
    expect(breadcrumbs('/projects/nrd/envs/test/secrets/main')).toEqual([
      { label: 'Projects', to: '/projects' },
      { label: 'nrd', to: '/projects/nrd' },
      { label: 'test', to: '/projects/nrd/envs/test' },
      { label: 'main' },
    ])
  })
})

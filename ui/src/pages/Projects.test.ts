import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type Me, type ProjectSummary } from '../api'
import Projects from './Projects'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const admin: Me = { name: 'root', root: true, admin: true, bindings: {} }
const existing: ProjectSummary = {
  name: 'platezhi',
  slug: 'platezhi',
  display_name: 'Платежи',
  revision: 1,
  env_count: 0,
  secret_count: 0,
  envs: [],
}

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

function setValue(element: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
}

function button(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.textContent?.trim() === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

describe('Projects slug creation', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    vi.spyOn(api, 'projects').mockResolvedValue([existing])
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    vi.restoreAllMocks()
  })

  it('auto-generates a slug and applies the conflict suggestion', async () => {
    const create = vi.spyOn(api, 'createProject').mockResolvedValue({
      name: 'platezhi-2',
      slug: 'platezhi-2',
      display_name: 'Платежи',
      revision: 1,
    })
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          { initialEntries: ['/projects'] },
          createElement(
            Routes,
            null,
            createElement(
              Route,
              { element: createElement(Outlet, { context: { me: admin, loading: false, error: null } }) },
              createElement(Route, { path: '/projects', element: createElement(Projects) }),
              createElement(Route, { path: '/projects/:project', element: createElement('div', null, 'project page') }),
            ),
          ),
        ),
      )
    })
    await flush()
    await act(async () => {
      button('New project').click()
    })
    const name = document.querySelector<HTMLInputElement>('#new-project-name')
    const slug = document.querySelector<HTMLInputElement>('#new-project-slug')
    if (name === null || slug === null) {
      throw new Error('project fields not found')
    }
    await act(async () => {
      setValue(name, 'Платежи')
    })
    expect(slug.value).toBe('platezhi')
    expect(document.body.textContent).toContain('already taken')
    const suggestion = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find((item) =>
      item.textContent?.includes('Use platezhi-2'),
    )
    if (suggestion === undefined) {
      throw new Error('suggestion not found')
    }
    await act(async () => {
      suggestion.click()
    })
    expect(slug.value).toBe('platezhi-2')
    await act(async () => {
      button('Create project').click()
    })
    await flush()
    expect(create).toHaveBeenCalledWith({ slug: 'platezhi-2', displayName: 'Платежи' })
    expect(document.body.textContent).toContain('project page')
  })
})

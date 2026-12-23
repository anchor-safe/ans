import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type Project, type ProjectSummary } from '../api'
import QuickOpen, { buildQuickEntries, filterQuickEntries } from './QuickOpen'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const summary: ProjectSummary = {
  name: 'payments',
  revision: 4,
  env_count: 1,
  secret_count: 1,
  envs: [{ name: 'prod', secret_count: 1 }],
}

const detail: Project = {
  project: 'payments',
  revision: 4,
  envs: {
    prod: {
      created_at: '2026-12-17T00:00:00Z',
      secrets: {
        database: {
          revision: 2,
          updated_at: '2026-12-17T00:00:00Z',
          fields: ['password', 'user'],
        },
      },
    },
  },
}

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(input, value)
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

function byLabel(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.getAttribute('aria-label') === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0))
  })
}

describe('QuickOpen', () => {
  let root: ReturnType<typeof createRoot> | null = null
  let writeText: ReturnType<typeof vi.fn>

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    vi.spyOn(api, 'project').mockResolvedValue(detail)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
    vi.restoreAllMocks()
  })

  it('builds and filters metadata-only entries including field references', () => {
    const entries = buildQuickEntries([summary], [detail])
    expect(entries.map((entry) => [entry.kind, entry.label, entry.subtitle])).toEqual([
      ['project', 'payments', undefined],
      ['env', 'prod', 'payments/prod'],
      ['secret', 'database', 'payments/prod/database'],
      ['field', 'payments/prod/database#password', undefined],
      ['field', 'payments/prod/database#user', undefined],
    ])
    expect(filterQuickEntries(entries, 'payments/prod/database')).toHaveLength(3)
    const password = filterQuickEntries(entries, 'password')
    expect(password).toHaveLength(1)
    expect(password[0].reference).toBe('<ans:payments/prod/database#password>')
    expect(filterQuickEntries(entries, 'missing')).toEqual([])
  })

  it('opens with Ctrl+K, copies a field reference and navigates with Enter', async () => {
    const secretSpy = vi.spyOn(api, 'secret')
    await act(async () => {
      root?.render(
        createElement(
          MemoryRouter,
          { initialEntries: ['/'] },
          createElement(
            Routes,
            null,
            createElement(Route, { path: '/', element: createElement(QuickOpen, { projects: [summary] }) }),
            createElement(Route, {
              path: '/projects/:project/envs/:env/secrets/:secret',
              element: createElement('div', null, 'secret page'),
            }),
          ),
        ),
      )
    })
    await flush()

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }))
    })
    await flush()
    expect(document.body.textContent).toContain('Quick open')
    expect(api.project).toHaveBeenCalledWith('payments')

    const input = document.querySelector<HTMLInputElement>(
      'input[aria-label="Search projects, environments, secrets and fields"]',
    )
    if (input === null) {
      throw new Error('quick open input not found')
    }
    await act(async () => {
      setInputValue(input, 'password')
    })
    await flush()
    expect(document.body.textContent).toContain('payments/prod/database#password')

    await act(async () => {
      byLabel('Copy reference for payments/prod/database#password').click()
    })
    await flush()
    expect(writeText).toHaveBeenCalledWith('<ans:payments/prod/database#password>')
    expect(document.body.textContent).toContain('Copied <ans:payments/prod/database#password>.')

    await act(async () => {
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    })
    await flush()
    expect(document.body.textContent).toContain('secret page')
    expect(secretSpy).not.toHaveBeenCalled()
  })
})

import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import type { Me } from '../api'
import RequireAdmin from './RequireAdmin'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const admin: Me = { name: 'root', root: true, admin: true, bindings: {} }

function Shell({ loading }: { loading: boolean }) {
  return createElement(Outlet, { context: { me: admin, loading, error: null } })
}

describe('RequireAdmin', () => {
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
  })

  it('keeps the page mounted while /v1/me refreshes', async () => {
    const tree = (_loading: boolean) =>
      createElement(
        MemoryRouter,
        { initialEntries: ['/access'] },
        createElement(
          Routes,
          null,
          createElement(
            Route,
            { element: Shell({ loading: _loading }) },
            createElement(
              Route,
              { path: '/access', element: createElement(RequireAdmin, null, createElement('div', null, 'secret page')) },
            ),
          ),
        ),
      )

    await act(async () => {
      root?.render(tree(false))
    })
    expect(document.body.textContent).toContain('secret page')

    await act(async () => {
      root?.render(tree(true))
    })
    expect(document.body.textContent).toContain('secret page')
  })
})

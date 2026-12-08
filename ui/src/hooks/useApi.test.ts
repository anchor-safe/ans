import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { invalidate } from '../refresh'
import { useApi } from './useApi'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function Probe({ load }: { load: () => Promise<number> }) {
  const { data } = useApi(load, [])
  return createElement('span', null, data === null ? 'none' : String(data))
}

describe('useApi refresh subscription', () => {
  let container: HTMLDivElement | null = null
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    container = document.createElement('div')
    root = createRoot(container)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    container?.remove()
    container = null
    root = null
  })

  it('refetches when invalidate runs', async () => {
    const load = vi.fn().mockResolvedValueOnce(1).mockResolvedValueOnce(2)
    await act(async () => {
      root?.render(createElement(Probe, { load }))
    })
    expect(container?.textContent).toBe('1')
    expect(load).toHaveBeenCalledTimes(1)

    await act(async () => {
      invalidate()
    })

    expect(load).toHaveBeenCalledTimes(2)
    expect(container?.textContent).toBe('2')
  })

  it('stops refetching after unmount', async () => {
    const load = vi.fn().mockResolvedValue(1)
    await act(async () => {
      root?.render(createElement(Probe, { load }))
    })
    await act(async () => {
      root?.unmount()
    })
    root = null

    invalidate()

    expect(load).toHaveBeenCalledTimes(1)
  })
})

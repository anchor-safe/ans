import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  beginRequest,
  endRequest,
  pendingRequests,
  subscribeProgress,
} from './progress'

describe('progress store', () => {
  afterEach(() => {
    while (pendingRequests() > 0) {
      endRequest()
    }
  })

  it('tracks concurrent requests', () => {
    beginRequest()
    beginRequest()
    expect(pendingRequests()).toBe(2)
    endRequest()
    expect(pendingRequests()).toBe(1)
    endRequest()
    expect(pendingRequests()).toBe(0)
    endRequest()
    expect(pendingRequests()).toBe(0)
  })

  it('notifies subscribers and stops after unsubscribe', () => {
    const listener = vi.fn()
    const unsubscribe = subscribeProgress(listener)

    beginRequest()
    endRequest()
    expect(listener).toHaveBeenCalledTimes(2)

    unsubscribe()
    beginRequest()
    endRequest()
    expect(listener).toHaveBeenCalledTimes(2)
  })
})

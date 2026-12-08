import { describe, expect, it, vi } from 'vitest'
import { invalidate, subscribeRefresh } from './refresh'

describe('refresh bus', () => {
  it('notifies every subscriber', () => {
    const first = vi.fn()
    const second = vi.fn()
    const unsubscribeFirst = subscribeRefresh(first)
    const unsubscribeSecond = subscribeRefresh(second)

    invalidate()

    expect(first).toHaveBeenCalledTimes(1)
    expect(second).toHaveBeenCalledTimes(1)
    unsubscribeFirst()
    unsubscribeSecond()
  })

  it('stops notifying after unsubscribe', () => {
    const listener = vi.fn()
    const unsubscribe = subscribeRefresh(listener)

    invalidate()
    unsubscribe()
    invalidate()

    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('allows a listener to unsubscribe during notification', () => {
    const calls: string[] = []
    let unsubscribeSecond = () => {}
    const unsubscribeFirst = subscribeRefresh(() => {
      calls.push('first')
      unsubscribeSecond()
    })
    unsubscribeSecond = subscribeRefresh(() => {
      calls.push('second')
    })

    invalidate()
    invalidate()

    expect(calls).toEqual(['first', 'second', 'first'])
    unsubscribeFirst()
  })
})

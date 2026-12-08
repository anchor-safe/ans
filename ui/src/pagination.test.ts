import { describe, expect, it } from 'vitest'
import { paginate } from './pagination'

const items = Array.from({ length: 25 }, (_, index) => index + 1)

describe('paginate', () => {
  it('returns the requested page and counts', () => {
    const page = paginate(items, 2, 10)
    expect(page.items).toEqual([11, 12, 13, 14, 15, 16, 17, 18, 19, 20])
    expect(page.page).toBe(2)
    expect(page.pages).toBe(3)
    expect(page.total).toBe(25)
    expect(page.from).toBe(11)
    expect(page.to).toBe(20)
  })

  it('clamps a page above the range', () => {
    const page = paginate(items, 9, 10)
    expect(page.page).toBe(3)
    expect(page.items).toEqual([21, 22, 23, 24, 25])
    expect(page.from).toBe(21)
    expect(page.to).toBe(25)
  })

  it('clamps a page below the range', () => {
    const page = paginate(items, 0, 10)
    expect(page.page).toBe(1)
    expect(page.from).toBe(1)
    expect(page.to).toBe(10)
  })

  it('keeps an exact multiple on the last page', () => {
    const page = paginate(items.slice(0, 20), 2, 10)
    expect(page.pages).toBe(2)
    expect(page.page).toBe(2)
    expect(page.items).toEqual([11, 12, 13, 14, 15, 16, 17, 18, 19, 20])
  })

  it('handles an empty list', () => {
    const page = paginate([], 3, 10)
    expect(page.items).toEqual([])
    expect(page.page).toBe(1)
    expect(page.pages).toBe(1)
    expect(page.total).toBe(0)
    expect(page.from).toBe(0)
    expect(page.to).toBe(0)
  })

  it('never divides by a non-positive page size', () => {
    const page = paginate(items, 1, 0)
    expect(page.items).toEqual([1])
    expect(page.pages).toBe(25)
  })
})

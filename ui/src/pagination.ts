export interface Page<T> {
  items: T[]
  page: number
  pages: number
  total: number
  from: number
  to: number
}

// paginate slices items for one page and clamps the requested page to the
// available range, so a shrinking search result never shows an empty page.
export function paginate<T>(items: T[], page: number, pageSize: number): Page<T> {
  const size = Math.max(1, Math.floor(pageSize))
  const total = items.length
  const pages = Math.max(1, Math.ceil(total / size))
  const current = Math.min(Math.max(1, Math.floor(page)), pages)
  const start = (current - 1) * size
  const end = Math.min(start + size, total)
  return {
    items: items.slice(start, end),
    page: current,
    pages,
    total,
    from: total === 0 ? 0 : start + 1,
    to: end,
  }
}

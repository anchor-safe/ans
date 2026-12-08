import { plural } from '../format'
import { Button, cx } from './ui'

export interface PagerProps {
  page: number
  pages: number
  from: number
  to: number
  total: number
  noun: string
  onPage: (page: number) => void
  className?: string
}

// Pager reports the visible range and moves through a client-side page set.
// It renders nothing when there is no data.
export function Pager({ page, pages, from, to, total, noun, onPage, className }: PagerProps) {
  if (total === 0) {
    return null
  }
  return (
    <nav
      aria-label={`${noun} pages`}
      className={cx('flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3', className)}
    >
      <span className="text-2xs text-muted">
        Showing {from}–{to} of {total} {plural(total, noun, `${noun}s`)}
      </span>
      {pages > 1 && (
        <span className="flex items-center gap-2">
          <Button size="sm" onClick={() => onPage(page - 1)} disabled={page <= 1}>
            Previous
          </Button>
          <span className="text-2xs text-muted">
            Page {page} of {pages}
          </span>
          <Button size="sm" onClick={() => onPage(page + 1)} disabled={page >= pages}>
            Next
          </Button>
        </span>
      )}
    </nav>
  )
}

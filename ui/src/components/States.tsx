import type { ReactNode } from 'react'
import type { ErrorDescription } from '../api'
import { AlertIcon } from './icons'
import { Button } from './ui'

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <p role="status" className="mt-6 flex items-center gap-2 text-sm text-muted">
      <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-accent" />
      {label}
    </p>
  )
}

export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <p className="mt-6 rounded-card border border-dashed border-line-strong bg-surface px-6 py-8 text-sm text-muted">
      {children}
    </p>
  )
}

export function RetryBanner({ error, onRetry }: { error: ErrorDescription; onRetry: () => void }) {
  return (
    <div role="alert" className="mt-4 flex gap-2.5 rounded-card border border-warn/30 bg-warn-soft p-4 text-sm text-warn">
      <AlertIcon className="mt-0.5 h-4 w-4 shrink-0" />
      <div>
        <p className="font-medium">{error.message}</p>
        <p className="mt-1 text-warn/80">{error.action}</p>
        <Button size="sm" variant="secondary" className="mt-2" onClick={onRetry}>
          Retry
        </Button>
      </div>
    </div>
  )
}

export function ErrorState({ error, onRetry }: { error: ErrorDescription; onRetry: () => void }) {
  if (error.code === 'not_ready') {
    return <RetryBanner error={error} onRetry={onRetry} />
  }
  return (
    <div role="alert" className="mt-4 flex gap-2.5 rounded-card border border-danger/30 bg-danger-soft p-4 text-sm text-danger">
      <AlertIcon className="mt-0.5 h-4 w-4 shrink-0" />
      <div>
        <p className="font-medium">
          <span className="font-mono text-xs">{error.code}</span> {error.message}
        </p>
        <p className="mt-1 text-danger/80">{error.action}</p>
        <Button size="sm" variant="secondary" className="mt-2" onClick={onRetry}>
          Retry
        </Button>
      </div>
    </div>
  )
}

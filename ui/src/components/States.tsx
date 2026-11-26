import type { ReactNode } from 'react'
import type { ErrorDescription } from '../api'

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <p role="status" className="mt-6 text-sm text-slate-500">
      {label}
    </p>
  )
}

export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <p className="mt-6 rounded-lg border border-dashed border-slate-300 bg-white p-6 text-sm text-slate-600">{children}</p>
  )
}

export function RetryBanner({ error, onRetry }: { error: ErrorDescription; onRetry: () => void }) {
  return (
    <div role="alert" className="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900">
      <p className="font-medium">{error.message}</p>
      <p className="mt-1">{error.action}</p>
      <button type="button" onClick={onRetry} className="mt-2 rounded-md border border-amber-400 px-3 py-1 text-sm hover:bg-amber-100">
        Retry
      </button>
    </div>
  )
}

export function ErrorState({ error, onRetry }: { error: ErrorDescription; onRetry: () => void }) {
  if (error.code === 'not_ready') {
    return <RetryBanner error={error} onRetry={onRetry} />
  }
  return (
    <div role="alert" className="mt-4 rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-800">
      <p className="font-medium">
        <span className="font-mono text-xs">{error.code}</span> {error.message}
      </p>
      <p className="mt-1">{error.action}</p>
      <button type="button" onClick={onRetry} className="mt-2 underline">
        Retry
      </button>
    </div>
  )
}

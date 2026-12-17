import { api } from '../api'
import { useApi } from '../hooks/useApi'
import { Badge, Button } from './ui'

export interface SecretUsageProps {
  project: string
  env: string
  secret: string
}

function locationLabel(usage: {
  source_repo?: string
  source_path?: string
  source_revision?: string
}): string {
  return [usage.source_repo, usage.source_path, usage.source_revision].filter(Boolean).join(' · ')
}

function fieldsFromRefs(refs: string[]): string[] {
  return refs
    .map((ref) => {
      const index = ref.indexOf('#')
      return index === -1 ? ref : ref.slice(index + 1)
    })
    .sort()
}

export default function SecretUsage({ project, env, secret }: SecretUsageProps) {
  const { data, error, loading, reload } = useApi(
    () => api.secretRefs(project, env, secret),
    [project, env, secret],
  )
  const usages = data ?? []

  return (
    <section aria-label="Used by" className="border-t border-line px-4 py-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-xs font-semibold text-ink">Used by</h3>
        {data !== null && <Badge tone="neutral">{usages.length}</Badge>}
      </div>
      {loading && data === null && <p role="status" className="mt-2 text-xs text-muted">Loading usages…</p>}
      {error !== null && data === null && (
        <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-danger">
          <span>
            <span className="font-mono">{error.code}</span> {error.message}
          </span>
          <Button type="button" size="sm" variant="ghost" onClick={reload}>
            Retry
          </Button>
        </div>
      )}
      {!loading && error === null && usages.length === 0 && (
        <p className="mt-2 text-xs text-muted">No registered usages reference this secret.</p>
      )}
      {usages.length > 0 && (
        <ul className="mt-2 divide-y divide-line/70">
          {usages.map((usage, index) => {
            const location = locationLabel(usage)
            const consumer = usage.namespace === undefined || usage.namespace === '' ? usage.name : `${usage.namespace}/${usage.name}`
            return (
              <li key={`${usage.kind}-${consumer}-${location}-${index}`} className="py-2 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge tone={usage.kind === 'argocd' ? 'info' : 'accent'}>{usage.kind}</Badge>
                  <span className="min-w-0 truncate font-mono text-xs font-medium text-ink">{consumer}</span>
                  {usage.owner !== undefined && usage.owner !== '' && (
                    <span className="text-2xs text-muted">owner {usage.owner}</span>
                  )}
                  {usage.registered_by !== undefined && usage.registered_by !== '' && (
                    <span className="text-2xs text-muted-2">registered by {usage.registered_by}</span>
                  )}
                </div>
                {location !== '' && <p className="mt-0.5 break-all font-mono text-2xs text-muted">{location}</p>}
                <p className="mt-0.5 text-2xs text-muted">fields: {fieldsFromRefs(usage.refs).join(', ') || '—'}</p>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, describeError, type AuditEvent, type AuditPage, type ErrorDescription } from '../api'
import { ErrorState } from '../components/States'
import { Badge, Button, Dialog, Input, Panel, PanelHeader, Select } from '../components/ui'
import { relativeTime } from '../format'
import { auditDraftFromQuery, auditFiltersFromDraft, auditQuery, emptyAuditDraft, type AuditDraft, type AuditFilters } from '../audit'

function scopeLabel(event: AuditEvent): string {
  const base =
    event.project && event.env && event.secret
      ? `${event.project}/${event.env}/${event.secret}`
      : event.project && event.env
        ? `${event.project}/${event.env}`
        : event.project
  if (base && event.field) {
    return `${base}#${event.field}`
  }
  if (base) {
    return base
  }
  if (event.fields !== undefined && event.fields.length > 0) {
    return event.fields.join(', ')
  }
  return '—'
}

function sourceScopeLabel(event: AuditEvent): string {
  return [event.source_project, event.source_env, event.source_secret].filter(Boolean).join('/')
}

function decisionTone(decision: string): 'accent' | 'danger' {
  return decision === 'deny' ? 'danger' : 'accent'
}

export default function Audit() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [draft, setDraft] = useState<AuditDraft>(() => auditDraftFromQuery(searchParams.toString()))
  const [filters, setFilters] = useState<AuditFilters>(() => auditFiltersFromDraft(auditDraftFromQuery(searchParams.toString())))
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [next, setNext] = useState<string | null>(null)
  const [retention, setRetention] = useState<AuditPage['retention'] | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<ErrorDescription | null>(null)
  const [selected, setSelected] = useState<AuditEvent | null>(null)
  const [reloadKey, setReloadKey] = useState(0)
  const request = useRef(0)

  useEffect(() => {
    const id = ++request.current
    let cancelled = false
    setLoading(true)
    setError(null)
    api
      .audit(auditQuery(filters))
      .then((page) => {
        if (cancelled || id !== request.current) return
        setEvents(page.events)
        setNext(page.next_cursor)
        setRetention(page.retention)
      })
      .catch((reason: unknown) => {
        if (cancelled || id !== request.current) return
        setError(describeError(reason))
      })
      .finally(() => {
        if (!cancelled && id === request.current) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [filters, reloadKey])

  function apply(event: FormEvent) {
    event.preventDefault()
    setFilters(auditFiltersFromDraft(draft))
  }

  function reset() {
    setDraft(emptyAuditDraft)
    setFilters({})
    if (searchParams.toString() !== '') {
      setSearchParams({}, { replace: true })
    }
  }

  async function loadOlder() {
    if (next === null || loading) return
    const id = ++request.current
    setLoading(true)
    setError(null)
    try {
      const page = await api.audit(auditQuery(filters, next))
      if (id !== request.current) return
      setEvents((current) => [...current, ...page.events])
      setNext(page.next_cursor)
      setRetention(page.retention)
    } catch (reason) {
      if (id === request.current) setError(describeError(reason))
    } finally {
      if (id === request.current) setLoading(false)
    }
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Operations</p>
          <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Audit</h1>
          <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
            Replicated, value-free operations log. Filter by operation, decision, caller or scope; values and tokens
            never appear here.
          </p>
        </div>
        <Button variant="secondary" onClick={() => setReloadKey((value) => value + 1)} disabled={loading}>
          Refresh
        </Button>
      </div>

      <Panel className="mt-6">
        <PanelHeader
          title="Filters"
          description={
            retention === null
              ? 'Retention loads with the first page.'
              : `Retention: ${retention.max_events.toLocaleString()} events / ${retention.max_age}`
          }
        />
        <form onSubmit={apply} className="grid gap-3 px-4 py-4 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <label htmlFor="audit-op" className="mb-1.5 block text-xs font-medium text-ink">
              Operation
            </label>
            <Input
              id="audit-op"
              value={draft.op}
              onChange={(event) => setDraft({ ...draft, op: event.target.value })}
              placeholder="reveal"
              autoComplete="off"
            />
          </div>
          <div>
            <label htmlFor="audit-decision" className="mb-1.5 block text-xs font-medium text-ink">
              Decision
            </label>
            <Select
              id="audit-decision"
              value={draft.decision}
              onChange={(event) => setDraft({ ...draft, decision: event.target.value })}
            >
              <option value="">any</option>
              <option value="allow">allow</option>
              <option value="deny">deny</option>
            </Select>
          </div>
          <div>
            <label htmlFor="audit-caller" className="mb-1.5 block text-xs font-medium text-ink">
              Caller
            </label>
            <Input
              id="audit-caller"
              value={draft.caller}
              onChange={(event) => setDraft({ ...draft, caller: event.target.value })}
              placeholder="alice"
              autoComplete="off"
            />
          </div>
          <div>
            <label htmlFor="audit-project" className="mb-1.5 block text-xs font-medium text-ink">
              Project
            </label>
            <Input
              id="audit-project"
              value={draft.project}
              onChange={(event) => setDraft({ ...draft, project: event.target.value })}
              placeholder="payments"
              autoComplete="off"
            />
          </div>
          <div>
            <label htmlFor="audit-env" className="mb-1.5 block text-xs font-medium text-ink">
              Environment
            </label>
            <Input
              id="audit-env"
              value={draft.env}
              onChange={(event) => setDraft({ ...draft, env: event.target.value })}
              placeholder="dev"
              autoComplete="off"
            />
          </div>
          <div>
            <label htmlFor="audit-secret" className="mb-1.5 block text-xs font-medium text-ink">
              Secret
            </label>
            <Input
              id="audit-secret"
              value={draft.secret}
              onChange={(event) => setDraft({ ...draft, secret: event.target.value })}
              placeholder="database"
              autoComplete="off"
            />
          </div>
          <div>
            <label htmlFor="audit-from" className="mb-1.5 block text-xs font-medium text-ink">
              From
            </label>
            <Input
              id="audit-from"
              type="datetime-local"
              value={draft.from}
              onChange={(event) => setDraft({ ...draft, from: event.target.value })}
            />
          </div>
          <div>
            <label htmlFor="audit-to" className="mb-1.5 block text-xs font-medium text-ink">
              To
            </label>
            <Input
              id="audit-to"
              type="datetime-local"
              value={draft.to}
              onChange={(event) => setDraft({ ...draft, to: event.target.value })}
            />
          </div>
          <div className="flex items-end gap-2">
            <Button variant="primary" type="submit" disabled={loading}>
              Apply
            </Button>
            <Button variant="ghost" onClick={reset} disabled={loading}>
              Reset
            </Button>
          </div>
        </form>
      </Panel>

      {error !== null && <ErrorState error={error} onRetry={() => setReloadKey((value) => value + 1)} />}

      <Panel className="mt-4">
        <PanelHeader
          title="Events"
          description={loading && events.length === 0 ? 'Loading…' : `${events.length} loaded`}
        />
        {events.length === 0 && !loading && error === null && (
          <p className="px-4 py-8 text-center text-sm text-muted">No audit events match these filters.</p>
        )}
        {events.length > 0 && (
          <div className="divide-y divide-line">
            {events.map((event) => (
              <button
                key={event.id}
                type="button"
                onClick={() => setSelected(event)}
                className="grid w-full grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1 px-4 py-3 text-left transition-colors hover:bg-surface-muted sm:grid-cols-[120px_minmax(0,1fr)_90px_minmax(0,0.8fr)_minmax(0,0.8fr)_64px] sm:items-center"
              >
                <span className="text-2xs text-muted" title={new Date(event.ts).toLocaleString()}>
                  {relativeTime(event.ts)}
                </span>
                <span className="min-w-0 truncate font-mono text-xs text-ink">{event.op}</span>
                <Badge tone={decisionTone(event.decision)}>{event.decision}</Badge>
                <span className="min-w-0 truncate text-xs text-muted">{event.caller ?? '—'}</span>
                <span className="min-w-0 truncate font-mono text-2xs text-muted">{scopeLabel(event)}</span>
                <span className="text-right text-2xs text-muted">{event.duration_ms} ms</span>
              </button>
            ))}
          </div>
        )}
        {next !== null && (
          <div className="border-t border-line px-4 py-3">
            <Button variant="secondary" onClick={loadOlder} disabled={loading}>
              {loading ? 'Loading…' : 'Load older'}
            </Button>
          </div>
        )}
      </Panel>

      <Dialog
        open={selected !== null}
        title="Audit event"
        description="Value-free record stored in the replicated audit log."
        onClose={() => setSelected(null)}
      >
        {selected !== null && (
          <dl className="grid gap-2 text-xs sm:grid-cols-[140px_minmax(0,1fr)]">
            {(() => {
              const rows: Array<[string, string]> = [
                ['id', String(selected.id)],
                ['time', new Date(selected.ts).toISOString()],
                ['request', selected.request_id ?? '—'],
                ['operation', selected.op],
                ['decision', selected.decision],
                ['caller', selected.caller ?? '—'],
                ['caller id', selected.caller_id ?? '—'],
                ['scope', scopeLabel(selected)],
              ]
              const sourceScope = sourceScopeLabel(selected)
              if (sourceScope !== '') {
                rows.push(['source scope', sourceScope])
              }
              rows.push(
                ['fields', selected.fields?.join(', ') ?? selected.field ?? '—'],
                ['revision', selected.revision !== undefined ? String(selected.revision) : '—'],
                ['ciphertext sha256', selected.ciphertext_sha256 ?? '—'],
                ['duration', `${selected.duration_ms} ms`],
              )
              return rows.map(([label, value]) => (
                <div key={label} className="contents">
                  <dt className="font-medium text-muted">{label}</dt>
                  <dd className="break-all font-mono text-ink">{value}</dd>
                </div>
              ))
            })()}
          </dl>
        )}
      </Dialog>
    </section>
  )
}

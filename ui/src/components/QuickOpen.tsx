import { useEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, describeError, type Project, type ProjectSummary } from '../api'
import { CheckIcon, CopyIcon, SearchIcon } from './icons'
import { Badge, Dialog, IconButton } from './ui'

export type QuickEntryKind = 'project' | 'env' | 'secret' | 'field'

export interface QuickEntry {
  id: string
  kind: QuickEntryKind
  label: string
  subtitle?: string
  search?: string
  path: string
  reference?: string
}

const kindOrder: Record<QuickEntryKind, number> = { project: 0, env: 1, secret: 2, field: 3 }

export function buildQuickEntries(projects: ProjectSummary[], details: Project[]): QuickEntry[] {
  const byName = new Map(details.map((project) => [project.project, project]))
  const entries: QuickEntry[] = []
  for (const summary of [...projects].sort((a, b) => a.name.localeCompare(b.name))) {
    const projectSlug = summary.slug ?? summary.name
    const projectName = summary.display_name ?? projectSlug
    const projectPath = `/projects/${encodeURIComponent(projectSlug)}`
    entries.push({
      id: `project:${projectSlug}`,
      kind: 'project',
      label: projectName,
      subtitle: projectName === projectSlug ? undefined : projectSlug,
      search: [projectName, projectSlug, summary.description, ...(summary.tags ?? [])].filter(Boolean).join(' '),
      path: projectPath,
    })
    const detail = byName.get(summary.name)
    if (detail === undefined) {
      continue
    }
    for (const envSlug of Object.keys(detail.envs).sort()) {
      const env = detail.envs[envSlug]
      const envSlugValue = env.slug ?? envSlug
      const envName = env.display_name ?? envSlugValue
      const envPath = `${projectPath}/envs/${encodeURIComponent(envSlugValue)}`
      entries.push({
        id: `env:${projectSlug}/${envSlugValue}`,
        kind: 'env',
        label: envName,
        subtitle: `${projectSlug}/${envSlugValue}`,
        search: [envName, envSlugValue, projectSlug, env.description].filter(Boolean).join(' '),
        path: envPath,
      })
      for (const secretSlug of Object.keys(env.secrets).sort()) {
        const secret = env.secrets[secretSlug]
        const secretSlugValue = secret.slug ?? secretSlug
        const secretName = secret.display_name ?? secretSlugValue
        const secretPath = `${envPath}/secrets/${encodeURIComponent(secretSlugValue)}`
        entries.push({
          id: `secret:${projectSlug}/${envSlugValue}/${secretSlugValue}`,
          kind: 'secret',
          label: secretName,
          subtitle: `${projectSlug}/${envSlugValue}/${secretSlugValue}`,
          search: [secretName, secretSlugValue, secret.description, secret.owner, ...(secret.tags ?? [])].filter(Boolean).join(' '),
          path: secretPath,
        })
        for (const field of [...secret.fields].sort()) {
          const scope = `${projectSlug}/${envSlugValue}/${secretSlugValue}#${field}`
          entries.push({
            id: `field:${scope}`,
            kind: 'field',
            label: scope,
            search: [scope, secretName, ...(secret.tags ?? [])].filter(Boolean).join(' '),
            path: secretPath,
            reference: `<ans:${scope}>`,
          })
        }
      }
    }
  }
  return entries.sort((a, b) => {
    const byKind = kindOrder[a.kind] - kindOrder[b.kind]
    return byKind !== 0 ? byKind : a.label.localeCompare(b.label)
  })
}

export function filterQuickEntries(entries: QuickEntry[], query: string): QuickEntry[] {
  const needle = query.trim().toLowerCase()
  const matched =
    needle === ''
      ? entries
      : entries.filter((entry) =>
          [entry.label, entry.subtitle, entry.search]
            .filter((value): value is string => value !== undefined)
            .some((value) => value.toLowerCase().includes(needle)),
        )
  return matched.slice(0, 50)
}

export default function QuickOpen({ projects }: { projects: ProjectSummary[] }) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [details, setDetails] = useState<Project[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState(0)
  const [notice, setNotice] = useState<string | null>(null)
  const [copiedReference, setCopiedReference] = useState<string | null>(null)
  const copyTimer = useRef<number | null>(null)
  const projectKey = projects.map((project) => `${project.name}:${project.revision}`).join('|')

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setOpen(true)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  useEffect(() => {
    if (!open) {
      return
    }
    setQuery('')
    setSelected(0)
    setNotice(null)
    setCopiedReference(null)
    let cancelled = false
    setDetails([])
    setLoading(true)
    setError(null)
    Promise.all(projects.map((project) => api.project(project.name)))
      .then((loaded) => {
        if (!cancelled) {
          setDetails(loaded)
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) {
          setError(describeError(reason).message)
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false)
        }
      })
    return () => {
      cancelled = true
    }
    // Fetch only when the metadata scope changes, not on every parent render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, projectKey])

  useEffect(
    () => () => {
      if (copyTimer.current !== null) {
        window.clearTimeout(copyTimer.current)
      }
    },
    [],
  )

  const entries = useMemo(() => buildQuickEntries(projects, details), [projects, details])
  const filtered = useMemo(() => filterQuickEntries(entries, query), [entries, query])

  useEffect(() => {
    setSelected((current) => Math.min(current, Math.max(0, filtered.length - 1)))
  }, [filtered.length])

  function choose(entry: QuickEntry) {
    setOpen(false)
    navigate(entry.path)
  }

  async function copyReference(entry: QuickEntry) {
    if (entry.reference === undefined) {
      return
    }
    try {
      await navigator.clipboard.writeText(entry.reference)
      setCopiedReference(entry.id)
      setNotice(`Copied ${entry.reference}.`)
      if (copyTimer.current !== null) {
        window.clearTimeout(copyTimer.current)
      }
      copyTimer.current = window.setTimeout(() => setCopiedReference(null), 1500)
    } catch {
      setNotice('Copy failed.')
    }
  }

  function onInputKeyDown(event: ReactKeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setSelected((current) => (filtered.length === 0 ? 0 : (current + 1) % filtered.length))
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      setSelected((current) => (filtered.length === 0 ? 0 : (current - 1 + filtered.length) % filtered.length))
    } else if (event.key === 'Enter') {
      const entry = filtered[selected]
      if (entry !== undefined) {
        event.preventDefault()
        choose(entry)
      }
    }
  }

  return (
    <>
      <button
        type="button"
        aria-label="Quick search"
        onClick={() => setOpen(true)}
        className="flex h-8 items-center gap-1.5 rounded-control border border-line bg-surface-muted px-2 text-xs text-muted transition-colors hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
      >
        <SearchIcon className="h-3.5 w-3.5" />
        <span className="hidden sm:inline">Search</span>
        <kbd className="hidden rounded border border-line px-1 font-mono text-[10px] text-muted-2 lg:inline">⌘K</kbd>
      </button>
      <Dialog
        open={open}
        title="Quick open"
        description="Search visible projects, environments, secrets and fields by metadata. Secret values are never loaded."
        onClose={() => setOpen(false)}
        width="lg"
      >
        <label className="flex h-9 items-center gap-2 rounded-control border border-line-strong bg-surface px-2.5 focus-within:border-accent">
          <SearchIcon className="h-4 w-4 text-muted" />
          <input
            aria-label="Search projects, environments, secrets and fields"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setSelected(0)
            }}
            onKeyDown={onInputKeyDown}
            placeholder="Start typing a project, environment, secret or field…"
            autoComplete="off"
            spellCheck={false}
            className="w-full bg-transparent text-sm text-ink outline-none placeholder:text-muted-2"
          />
        </label>
        {notice !== null && (
          <p role="status" className="mt-2 rounded-control border border-accent/25 bg-accent-soft px-2.5 py-1.5 text-xs text-accent-deep">
            {notice}
          </p>
        )}
        {loading && <p role="status" className="mt-4 text-xs text-muted">Loading metadata…</p>}
        {error !== null && (
          <p role="alert" className="mt-4 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
            {error}
          </p>
        )}
        {!loading && error === null && filtered.length === 0 && (
          <p className="mt-4 py-4 text-center text-xs text-muted">No matching projects, environments, secrets or fields.</p>
        )}
        {filtered.length > 0 && (
          <div className="mt-3 max-h-80 divide-y divide-line overflow-y-auto rounded-control border border-line">
            {filtered.map((entry, index) => (
              <div
                key={entry.id}
                className={index === selected ? 'flex items-center gap-1 bg-accent-soft/60 px-1' : 'flex items-center gap-1 px-1'}
              >
                <button
                  type="button"
                  onMouseEnter={() => setSelected(index)}
                  onClick={() => choose(entry)}
                  className="flex min-w-0 flex-1 items-center gap-2 rounded-control px-2 py-2 text-left focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-accent"
                >
                  <Badge tone={entry.kind === 'field' ? 'accent' : 'neutral'}>{entry.kind}</Badge>
                  <span className="min-w-0 flex flex-col">
                    <span className={entry.kind === 'field' ? 'truncate font-mono text-xs text-ink' : 'truncate text-xs text-ink'}>{entry.label}</span>
                    {entry.subtitle !== undefined && <span className="truncate font-mono text-[10px] text-muted">{entry.subtitle}</span>}
                  </span>
                </button>
                {entry.reference !== undefined && (
                  <IconButton
                    label={`Copy reference for ${entry.label}`}
                    size="sm"
                    onClick={() => copyReference(entry)}
                  >
                    {copiedReference === entry.id ? (
                      <CheckIcon className="h-3.5 w-3.5 text-accent" />
                    ) : (
                      <CopyIcon className="h-3.5 w-3.5" />
                    )}
                  </IconButton>
                )}
              </div>
            ))}
          </div>
        )}
      </Dialog>
    </>
  )
}

import { useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useOutletContext } from 'react-router-dom'
import { ApiError, api, describeError, type ProjectSummary } from '../api'
import { ErrorState } from '../components/States'
import SlugFields from '../components/SlugFields'
import { ArrowRightIcon, GridIcon, PlusIcon, SearchIcon } from '../components/icons'
import { Badge, Button, Dialog, Panel } from '../components/ui'
import { Pager } from '../components/Pager'
import { plural } from '../format'
import { useApi } from '../hooks/useApi'
import { useSlugDraft } from '../hooks/useSlugDraft'
import { paginate } from '../pagination'
import { isValidSlug } from '../slug'
import { canCreateProject, type MeOutlet } from '../permissions'
import { invalidate } from '../refresh'

const PAGE_SIZE = 12

function ProjectCard({ project }: { project: ProjectSummary }) {
  return (
    <Link
      to={`/projects/${encodeURIComponent(project.name)}`}
      className="group flex flex-col rounded-card border border-line bg-surface p-4 shadow-card transition duration-150 hover:-translate-y-0.5 hover:border-line-strong hover:shadow-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
    >
      <span className="flex items-start gap-3">
        <span className="grid h-9 w-9 shrink-0 place-items-center rounded-[10px] bg-accent-soft text-accent-deep">
          <GridIcon className="h-4 w-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold text-ink">{project.display_name ?? project.name}</span>
          <span className="mt-0.5 block truncate font-mono text-2xs text-muted">{project.slug ?? project.name}</span>
          <span className="mt-1 block text-2xs text-muted">{plural(project.env_count, 'env', 'envs')} · {plural(project.secret_count, 'secret', 'secrets')}</span>
        </span>
        <ArrowRightIcon className="h-4 w-4 text-muted-2 transition-colors group-hover:text-accent" />
      </span>
      <span className="mt-4 flex items-center justify-between border-t border-line pt-3 text-2xs text-muted">
        <span>revision {project.revision}</span>
        <span className="font-medium text-accent-deep opacity-0 transition-opacity group-hover:opacity-100">Open project</span>
      </span>
    </Link>
  )
}

function ProjectSkeletons() {
  return (
    <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-[126px] animate-pulse rounded-card border border-line bg-surface p-4">
          <div className="flex items-start gap-3">
            <span className="h-9 w-9 rounded-[10px] bg-surface-muted" />
            <span className="mt-1 grid flex-1 gap-2">
              <span className="h-3 w-24 rounded bg-surface-muted" />
              <span className="h-2.5 w-16 rounded bg-surface-muted" />
            </span>
          </div>
          <div className="mt-5 h-px bg-line" />
        </div>
      ))}
    </div>
  )
}

export default function Projects() {
  const navigate = useNavigate()
  const outlet = useOutletContext<MeOutlet | undefined>()
  const admin = canCreateProject(outlet?.me ?? null)
  const { data, error, loading, reload } = useApi(() => api.projects(), [])

  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const draft = useSlugDraft('project')
  const [serverSuggestion, setServerSuggestion] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [createError, setCreateError] = useState<{ code: string; message: string } | null>(null)

  const needle = query.trim().toLowerCase()
  const filtered = useMemo(() => {
    if (data === null) {
      return []
    }
    return needle === ''
      ? data
      : data.filter((project) =>
          [project.name, project.slug, project.display_name, project.description, ...(project.tags ?? [])]
            .filter((value): value is string => value !== undefined)
            .some((value) => value.toLowerCase().includes(needle)),
        )
  }, [data, needle])
  const paged = paginate(filtered, page, PAGE_SIZE)

  const totalEnvs = data === null ? 0 : data.reduce((sum, project) => sum + project.env_count, 0)
  const totalSecrets = data === null ? 0 : data.reduce((sum, project) => sum + project.secret_count, 0)

  const takenSlugs = data === null ? [] : data.map((project) => project.slug ?? project.name)

  function openCreate() {
    draft.reset()
    setServerSuggestion(null)
    setCreateError(null)
    setCreating(true)
  }

  function closeCreate() {
    if (busy) {
      return
    }
    setCreating(false)
    draft.reset()
    setServerSuggestion(null)
    setCreateError(null)
  }

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const displayName = draft.displayName.trim()
    const slug = draft.slug.trim()
    if (displayName === '') {
      setCreateError({ code: 'invalid_argument', message: 'Enter a project name.' })
      return
    }
    if (!isValidSlug(slug, 'project')) {
      setCreateError({ code: 'invalid_argument', message: 'Enter a valid project slug.' })
      return
    }
    if (takenSlugs.includes(slug) && serverSuggestion === null) {
      setCreateError({ code: 'conflict', message: `Slug ${slug} is already taken.` })
      return
    }
    setBusy(true)
    setCreateError(null)
    try {
      const created = await api.createProject({ slug, displayName })
      invalidate()
      setCreating(false)
      navigate(`/projects/${encodeURIComponent(created.name)}`)
    } catch (reason) {
      const described = describeError(reason)
      if (reason instanceof ApiError && reason.status === 409 && typeof reason.details?.suggested_slug === 'string') {
        setServerSuggestion(reason.details.suggested_slug)
      }
      setCreateError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: `${described.message} ${described.action}`.trim(),
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Workspace</p>
          <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Projects</h1>
          <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
            Only projects your token can access are listed. Open one to browse its environments and secrets.
          </p>
          {data !== null && (
            <div className="mt-3 flex flex-wrap gap-1.5">
              <Badge tone="neutral">
                {needle === '' ? plural(data.length, 'project', 'projects') : `${filtered.length} of ${data.length} projects`}
              </Badge>
              <Badge tone="neutral">{plural(totalEnvs, 'env', 'envs')}</Badge>
              <Badge tone="neutral">{plural(totalSecrets, 'secret', 'secrets')}</Badge>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <label className="flex h-8 items-center gap-1.5 rounded-control border border-line bg-surface-muted px-2 text-muted focus-within:border-accent">
            <SearchIcon className="h-3.5 w-3.5" />
            <input
              value={query}
              onChange={(event) => {
                setQuery(event.target.value)
                setPage(1)
              }}
              placeholder="Search projects"
              aria-label="Search projects"
              className="w-32 bg-transparent text-xs text-ink outline-none placeholder:text-muted-2"
            />
          </label>
          <Button size="sm" onClick={reload} disabled={loading}>
            Refresh
          </Button>
          {admin && (
            <Button variant="primary" onClick={openCreate}>
              <PlusIcon className="h-4 w-4" />
              New project
            </Button>
          )}
        </div>
      </div>

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <ProjectSkeletons />}

      {data !== null && data.length === 0 && !loading && (
        <Panel className="mt-6">
          <div className="px-6 py-12 text-center">
            <span className="mx-auto grid h-11 w-11 place-items-center rounded-[12px] bg-accent-soft text-accent-deep">
              <GridIcon className="h-5 w-5" />
            </span>
            <h2 className="mt-3 text-base font-semibold text-ink">No projects yet</h2>
            <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-muted">
              {admin
                ? 'Create the first project, then add environments, secrets and bindings.'
                : 'No projects are visible to this token. Ask an administrator for a binding.'}
            </p>
            {admin && (
              <Button variant="primary" className="mt-4" onClick={openCreate}>
                <PlusIcon className="h-4 w-4" />
                New project
              </Button>
            )}
          </div>
        </Panel>
      )}

      {data !== null && data.length > 0 && filtered.length === 0 && (
        <Panel className="mt-6">
          <div className="px-6 py-12 text-center">
            <h2 className="text-base font-semibold text-ink">No projects match “{query}”</h2>
            <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-muted">
              Try a different name or clear the search.
            </p>
            <Button variant="secondary" size="sm" className="mt-4" onClick={() => setQuery('')}>
              Clear search
            </Button>
          </div>
        </Panel>
      )}

      {data !== null && paged.total > 0 && (
        <>
          <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {paged.items.map((project) => (
              <ProjectCard key={project.name} project={project} />
            ))}
          </div>
          <Pager
            page={paged.page}
            pages={paged.pages}
            from={paged.from}
            to={paged.to}
            total={paged.total}
            noun="project"
            onPage={setPage}
            className="mt-4"
          />
        </>
      )}

      <Dialog
        open={creating}
        title="New project"
        description="Create a named project inside this workspace. You can add secrets next."
        onClose={closeCreate}
        busy={busy}
        footer={
          <>
            <Button onClick={closeCreate} disabled={busy}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" form="create-project" disabled={busy}>
              {busy ? 'Creating…' : 'Create project'}
            </Button>
          </>
        }
      >
        <form id="create-project" onSubmit={create} className="space-y-3">
          <SlugFields
            kind="project"
            idPrefix="new-project"
            displayName={draft.displayName}
            slug={draft.slug}
            onDisplayNameChange={draft.setDisplayName}
            onSlugChange={draft.setSlug}
            onApplySuggestion={(value) => {
              draft.applySlug(value)
              setServerSuggestion(null)
              setCreateError(null)
            }}
            taken={takenSlugs}
            serverSuggestion={serverSuggestion}
            disabled={busy}
            namePlaceholder="Payments"
          />
          {createError !== null && (
            <p role="alert" className="rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
              <span className="font-mono">{createError.code}</span> {createError.message}
            </p>
          )}
        </form>
      </Dialog>
    </section>
  )
}

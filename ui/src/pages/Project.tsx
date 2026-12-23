import { useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { api, describeError, type Env } from '../api'
import ConfirmDialog from '../components/ConfirmDialog'
import { ErrorState } from '../components/States'
import SlugFields from '../components/SlugFields'
import { ArrowRightIcon, DatabaseIcon, PlusIcon, TrashIcon } from '../components/icons'
import { Badge, Button, Dialog, Field, IconButton, Input, Panel, RoleBadge, cx, type RoleName } from '../components/ui'
import { plural, relativeTime } from '../format'
import { useApi } from '../hooks/useApi'
import { useSlugDraft } from '../hooks/useSlugDraft'
import { canEdit, envRole, isAdmin, isDefaultViewer, projectRole, type MeOutlet } from '../permissions'
import { invalidate } from '../refresh'
import { isValidSlug } from '../slug'

function EnvironmentCard({
  project,
  name,
  env,
  role,
  scoped,
  canDelete,
  onDelete,
}: {
  project: string
  name: string
  env: Env
  role: RoleName | null
  scoped: boolean
  canDelete: boolean
  onDelete: () => void
}) {
  const displayName = env.display_name ?? env.slug ?? name
  const envSlug = env.slug ?? name
  const secrets = Object.values(env.secrets)
  const secretCount = secrets.length
  const updatedAt = secrets.reduce(
    (latest, secret) => (secret.updated_at > latest ? secret.updated_at : latest),
    env.created_at,
  )

  return (
    <div className="group relative h-full">
      <Link
        to={`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(name)}`}
        className={cx(
          'flex h-full flex-col rounded-card border border-line bg-surface p-4 shadow-card transition duration-150',
          'hover:-translate-y-0.5 hover:border-line-strong hover:shadow-lg',
          'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent',
          canDelete && 'pr-12',
        )}
      >
        <span className="flex items-start gap-3">
          <span className="grid h-9 w-9 shrink-0 place-items-center rounded-[10px] bg-accent-soft text-accent-deep">
            <DatabaseIcon className="h-4 w-4" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="flex flex-wrap items-center gap-1.5">
              <span className="truncate text-sm font-semibold text-ink">{displayName}</span>
              {role !== null ? <RoleBadge role={role} /> : scoped ? <Badge tone="neutral">scoped</Badge> : null}
            </span>
            <span className="mt-0.5 block truncate font-mono text-2xs text-muted">{envSlug}</span>
            <span className="mt-1 block truncate text-2xs text-muted">
              {env.description !== undefined && env.description !== '' ? env.description : 'No description'}
            </span>
          </span>
          <ArrowRightIcon className="h-4 w-4 shrink-0 text-muted-2 transition-colors group-hover:text-accent" />
        </span>
        <span className="mt-auto flex items-center justify-between border-t border-line pt-3 text-2xs text-muted">
          <span>{plural(secretCount, 'secret', 'secrets')}</span>
          <span>{relativeTime(updatedAt)}</span>
        </span>
      </Link>
      {canDelete && (
        <IconButton
          label={`Delete environment ${name}`}
          size="sm"
          className="absolute right-2 top-2 text-muted hover:bg-danger-soft hover:text-danger"
          onClick={onDelete}
        >
          <TrashIcon className="h-3.5 w-3.5" />
        </IconButton>
      )}
    </div>
  )
}

function EnvironmentSkeletons() {
  return (
    <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-[142px] animate-pulse rounded-card border border-line bg-surface p-4">
          <div className="flex items-start gap-3">
            <span className="h-9 w-9 rounded-[10px] bg-surface-muted" />
            <span className="mt-1 grid flex-1 gap-2">
              <span className="h-3 w-24 rounded bg-surface-muted" />
              <span className="h-2.5 w-20 rounded bg-surface-muted" />
            </span>
          </div>
          <div className="mt-6 h-px bg-line" />
          <div className="mt-3 flex justify-between">
            <span className="h-2.5 w-16 rounded bg-surface-muted" />
            <span className="h-2.5 w-12 rounded bg-surface-muted" />
          </div>
        </div>
      ))}
    </div>
  )
}

export default function Project() {
  const { project = '' } = useParams()
  const navigate = useNavigate()
  const outlet = useOutletContext<MeOutlet | undefined>()
  const me = outlet?.me ?? null
  const admin = isAdmin(me)
  const defaultViewer = isDefaultViewer(me)
  const projectEditor = canEdit(me, project)
  const { data, error, loading, reload } = useApi(() => api.project(project), [project])

  const [envCreating, setEnvCreating] = useState(false)
  const envDraft = useSlugDraft('env')
  const [serverSuggestion, setServerSuggestion] = useState<string | null>(null)
  const [envDescription, setEnvDescription] = useState('')
  const [envBusy, setEnvBusy] = useState(false)
  const [envError, setEnvError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<string | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const envs = useMemo(
    () => (data === null ? [] : Object.entries(data.envs).sort(([a], [b]) => a.localeCompare(b))),
    [data],
  )
  const totalSecrets = envs.reduce((sum, [, env]) => sum + Object.keys(env.secrets).length, 0)
  const headerRole: RoleName | null = admin
    ? 'admin'
    : (projectRole(me, project) ?? (defaultViewer ? 'viewer' : null))

  function hasScopedSecrets(env: string): boolean {
    if (me === null) {
      return false
    }
    const prefix = `${project}/${env}/`
    return Object.keys(me.bindings).some((scope) => scope.startsWith(prefix))
  }

  const takenEnvSlugs = data === null ? [] : Object.keys(data.envs)

  function openEnvCreate() {
    envDraft.reset()
    setServerSuggestion(null)
    setEnvDescription('')
    setEnvError(null)
    setEnvCreating(true)
  }

  function closeEnvCreate() {
    if (envBusy) {
      return
    }
    setEnvCreating(false)
    envDraft.reset()
    setServerSuggestion(null)
    setEnvDescription('')
    setEnvError(null)
  }

  async function createEnv(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const displayName = envDraft.displayName.trim()
    const slug = envDraft.slug.trim()
    if (displayName === '') {
      setEnvError('Enter an environment name.')
      return
    }
    if (!isValidSlug(slug, 'env')) {
      setEnvError('Enter a valid environment slug.')
      return
    }
    if (takenEnvSlugs.includes(slug) && serverSuggestion === null) {
      setEnvError(`Slug ${slug} is already taken.`)
      return
    }
    setEnvBusy(true)
    setEnvError(null)
    try {
      const created = await api.createEnv(project, { slug, displayName, description: envDescription.trim() })
      invalidate()
      setEnvCreating(false)
      navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(created.env)}`)
    } catch (reason) {
      const described = describeError(reason)
      if (reason instanceof Error && 'details' in reason) {
        const details = (reason as { details?: Record<string, unknown> }).details
        if (typeof details?.suggested_slug === 'string') {
          setServerSuggestion(details.suggested_slug)
        }
      }
      setEnvError(`${described.message} ${described.action}`.trim())
    } finally {
      setEnvBusy(false)
    }
  }

  async function deleteEnv() {
    if (deleting === null) {
      return
    }
    setDeleteBusy(true)
    setDeleteError(null)
    try {
      await api.deleteEnv(project, deleting)
      invalidate()
      setDeleting(null)
    } catch (reason) {
      setDeleteError(describeError(reason).message)
    } finally {
      setDeleteBusy(false)
    }
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Project</p>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <h1 className="truncate text-2xl font-semibold tracking-tight text-ink sm:text-3xl">{data?.display_name ?? project}</h1>
            {headerRole !== null ? <RoleBadge role={headerRole} /> : envs.length > 0 ? <Badge tone="neutral">scoped</Badge> : null}
          </div>
          <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
            {projectEditor
              ? 'Open an environment to manage its secrets, or create a new one.'
              : defaultViewer
                ? 'Open an environment to browse its secrets; editing is limited to your editor scopes.'
                : 'Only environments with secrets bound to you are visible.'}
          </p>
          {data !== null && (
            <div className="mt-3 flex flex-wrap items-center gap-1.5">
              <Badge tone="neutral">slug {data.slug ?? project}</Badge>
              <Badge tone="neutral">{plural(envs.length, 'env', 'envs')}</Badge>
              <Badge tone="neutral">{plural(totalSecrets, 'secret', 'secrets')}</Badge>
              <Badge tone="neutral">revision {data.revision}</Badge>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" onClick={reload} disabled={loading}>
            Refresh
          </Button>
          {projectEditor && (
            <Button variant="primary" onClick={openEnvCreate}>
              <PlusIcon className="h-4 w-4" />
              New environment
            </Button>
          )}
        </div>
      </div>

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <EnvironmentSkeletons />}

      {data !== null && envs.length === 0 && (
        <Panel className="mt-6">
          <div className="px-6 py-12 text-center">
            <span className="mx-auto grid h-11 w-11 place-items-center rounded-[12px] bg-accent-soft text-accent-deep">
              <DatabaseIcon className="h-5 w-5" />
            </span>
            <h2 className="mt-3 text-base font-semibold text-ink">No environments yet</h2>
            <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-muted">
              {projectEditor
                ? 'Create an environment such as dev, test or prod, then add its secrets.'
                : 'No environment in this project has secrets visible to your token.'}
            </p>
            {projectEditor && (
              <Button variant="primary" className="mt-4" onClick={openEnvCreate}>
                <PlusIcon className="h-4 w-4" />
                New environment
              </Button>
            )}
          </div>
        </Panel>
      )}

      {data !== null && envs.length > 0 && (
        <div className="mt-6 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {envs.map(([name, env]) => (
            <EnvironmentCard
              key={name}
              project={project}
              name={name}
              env={env}
              role={admin ? 'admin' : envRole(me, project, name)}
              scoped={hasScopedSecrets(name)}
              canDelete={projectEditor && Object.keys(env.secrets).length === 0}
              onDelete={() => {
                setDeleteError(null)
                setDeleting(name)
              }}
            />
          ))}
        </div>
      )}

      <Dialog
        open={envCreating}
        title="New environment"
        description="Environments group secrets inside this project."
        onClose={closeEnvCreate}
        busy={envBusy}
        footer={
          <>
            <Button onClick={closeEnvCreate} disabled={envBusy}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" form="env-form" disabled={envBusy}>
              {envBusy ? 'Creating…' : 'Create environment'}
            </Button>
          </>
        }
      >
        <form id="env-form" onSubmit={createEnv} className="space-y-3">
          <SlugFields
            kind="env"
            idPrefix="env"
            displayName={envDraft.displayName}
            slug={envDraft.slug}
            onDisplayNameChange={envDraft.setDisplayName}
            onSlugChange={envDraft.setSlug}
            onApplySuggestion={(value) => {
              envDraft.applySlug(value)
              setServerSuggestion(null)
              setEnvError(null)
            }}
            taken={takenEnvSlugs}
            serverSuggestion={serverSuggestion}
            disabled={envBusy}
            namePlaceholder="Production"
          />
          <Field label="Description" htmlFor="env-description">
            <Input
              id="env-description"
              value={envDescription}
              onChange={(event) => setEnvDescription(event.target.value)}
              placeholder="Development"
              autoComplete="off"
              disabled={envBusy}
            />
          </Field>
          {envError !== null && (
            <p role="alert" className="rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
              {envError}
            </p>
          )}
        </form>
      </Dialog>

      <ConfirmDialog
        open={deleting !== null}
        title={`Delete ${deleting ?? ''}?`}
        description={`This removes the empty environment ${project}/${deleting ?? ''}. Secrets must be deleted first.`}
        confirmLabel="Delete environment"
        busy={deleteBusy}
        error={deleteError}
        onConfirm={deleteEnv}
        onCancel={() => {
          if (!deleteBusy) {
            setDeleting(null)
          }
        }}
      />
    </section>
  )
}

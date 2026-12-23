import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { ApiError, api, describeError, type SecretSummary } from '../api'
import { SecretDetail } from '../components/SecretDetail'
import SecretFieldsEditor from '../components/SecretFieldsEditor'
import { ErrorState } from '../components/States'
import SlugFields from '../components/SlugFields'
import { ArrowRightIcon, DatabaseIcon, LockIcon, PlusIcon, SearchIcon } from '../components/icons'
import { Pager } from '../components/Pager'
import { Badge, Button, Dialog, Panel, PanelHeader, RoleBadge, Select, cx, type RoleName } from '../components/ui'
import { plural, relativeTime } from '../format'
import { useApi } from '../hooks/useApi'
import { useSlugDraft } from '../hooks/useSlugDraft'
import { paginate } from '../pagination'
import {
  canCreateSecret,
  isAdmin,
  isDefaultViewer,
  envRole,
  roleFor,
  type MeOutlet,
} from '../permissions'
import { invalidate } from '../refresh'
import { isValidSlug } from '../slug'

const PAGE_SIZE = 20

function SecretRow({
  project,
  env,
  secret,
  summary,
  role,
  selected,
}: {
  project: string
  env: string
  secret: string
  summary: SecretSummary
  role: RoleName | null
  selected: boolean
}) {
  return (
    <Link
      to={`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}`}
      aria-current={selected ? 'page' : undefined}
      className={cx(
        'group flex items-center gap-3 rounded-control border px-3 py-2.5 transition-colors',
        selected
          ? 'border-accent/30 bg-accent-soft/40'
          : 'border-transparent hover:border-line hover:bg-surface-muted',
      )}
    >
      <span className="grid h-8 w-8 shrink-0 place-items-center rounded-[9px] bg-accent-soft text-accent-deep">
        <LockIcon className="h-4 w-4" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium text-ink">{summary.display_name ?? secret}</span>
        <span className="mt-0.5 flex flex-wrap items-center gap-1.5 text-2xs text-muted">
          <span className="font-mono">{summary.slug ?? secret}</span>
          <span className="h-0.5 w-0.5 rounded-full bg-line-strong" />
          <span>{plural(summary.fields.length, 'field', 'fields')}</span>
          <span className="h-0.5 w-0.5 rounded-full bg-line-strong" />
          <span>{relativeTime(summary.updated_at)}</span>
        </span>
      </span>
      <span className="flex shrink-0 flex-col items-end gap-1">
        {role !== null && <RoleBadge role={role} />}
        <span className="font-mono text-[10px] text-muted-2">rev {summary.revision}</span>
      </span>
      <ArrowRightIcon className="h-3.5 w-3.5 shrink-0 text-muted-2 opacity-0 transition-opacity group-hover:opacity-100" />
    </Link>
  )
}

function ListSkeleton() {
  return (
    <div className="space-y-1 p-2" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="flex h-[58px] animate-pulse items-center gap-3 rounded-control px-3">
          <span className="h-8 w-8 rounded-[9px] bg-surface-muted" />
          <span className="grid flex-1 gap-2">
            <span className="h-2.5 w-24 rounded bg-surface-muted" />
            <span className="h-2 w-16 rounded bg-surface-muted" />
          </span>
        </div>
      ))}
    </div>
  )
}

export default function Environment() {
  const params = useParams()
  const navigate = useNavigate()
  const project = params.project ?? ''
  const env = params.env ?? ''
  const selected = params.secret ?? ''
  const outlet = useOutletContext<MeOutlet | undefined>()
  const me = outlet?.me ?? null
  const admin = isAdmin(me)
  const defaultViewer = isDefaultViewer(me)
  const { data, error, loading, reload } = useApi(() => api.project(project), [project])
  const envNames = data === null ? [] : Object.keys(data.envs).sort((a, b) => a.localeCompare(b))
  const envMeta = data === null ? undefined : data.envs[env]
  const envMissing = data !== null && envMeta === undefined
  const creator = envMeta !== undefined && canCreateSecret(me, project, env)
  const headerRole: RoleName | null = admin
    ? 'admin'
    : (envMeta === undefined ? null : envRole(me, project, env))

  const [filter, setFilter] = useState('')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const secretDraft = useSlugDraft('secret')
  const [serverSuggestion, setServerSuggestion] = useState<string | null>(null)
  const [createFields, setCreateFields] = useState<Record<string, string> | null>({})
  const [busy, setBusy] = useState(false)
  const [createError, setCreateError] = useState<{ code: string; message: string } | null>(null)

  useEffect(() => {
    setFilter('')
    setPage(1)
    setCreating(false)
    secretDraft.reset()
    setServerSuggestion(null)
    setCreateFields({})
    setCreateError(null)
  }, [project, env])

  const secrets: Array<[string, SecretSummary]> =
    envMeta === undefined ? [] : Object.entries(envMeta.secrets).sort(([a], [b]) => a.localeCompare(b))
  const needle = filter.trim().toLowerCase()
  const visible = useMemo(
    () => (needle === '' ? secrets : secrets.filter(([secret]) => secret.toLowerCase().includes(needle))),
    [data, env, needle],
  )
  const paged = paginate(visible, page, PAGE_SIZE)
  const detailRole: RoleName | null = selected === '' ? null : admin ? 'admin' : roleFor(me, project, env, selected)
  const selectedMissing = selected !== '' && envMeta !== undefined && envMeta.secrets[selected] === undefined

  function switchEnv(next: string) {
    if (next === env) {
      return
    }
    navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(next)}`)
  }

  const takenSecretSlugs = envMeta === undefined ? [] : Object.keys(envMeta.secrets)

  function openCreate() {
    secretDraft.reset()
    setServerSuggestion(null)
    setCreateFields({})
    setCreateError(null)
    setCreating(true)
  }

  function closeCreate() {
    if (busy) {
      return
    }
    setCreating(false)
    secretDraft.reset()
    setServerSuggestion(null)
    setCreateFields({})
    setCreateError(null)
  }

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const displayName = secretDraft.displayName.trim()
    const slug = secretDraft.slug.trim()
    if (displayName === '') {
      setCreateError({ code: 'invalid_argument', message: 'Enter a secret name.' })
      return
    }
    if (!isValidSlug(slug, 'secret')) {
      setCreateError({ code: 'invalid_argument', message: 'Enter a valid secret slug.' })
      return
    }
    if (takenSecretSlugs.includes(slug) && serverSuggestion === null) {
      setCreateError({ code: 'conflict', message: `Slug ${slug} is already taken.` })
      return
    }
    if (createFields === null) {
      setCreateError({ code: 'invalid_input', message: 'Fix the field errors before creating the secret.' })
      return
    }
    setBusy(true)
    setCreateError(null)
    try {
      const created = await api.createSecret(project, env, { slug, displayName, fields: createFields })
      invalidate()
      setCreating(false)
      navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(created.secret)}`)
    } catch (reason) {
      const described = describeError(reason)
      if (reason instanceof ApiError && typeof reason.details?.suggested_slug === 'string') {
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

  if (error !== null) {
    return (
      <section>
        <ErrorState error={error} onRetry={reload} />
      </section>
    )
  }

  if (envMissing) {
    return (
      <section>
        <Panel>
          <div className="px-6 py-12 text-center">
            <span className="mx-auto grid h-11 w-11 place-items-center rounded-[12px] bg-accent-soft text-accent-deep">
              <DatabaseIcon className="h-5 w-5" />
            </span>
            <h1 className="mt-3 text-base font-semibold text-ink">Environment not found</h1>
            <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-muted">
              {env} does not exist in {project}, or no secret in it is visible to your token.
            </p>
            <Button variant="primary" className="mt-4" onClick={() => navigate(`/projects/${encodeURIComponent(project)}`)}>
              Back to environments
            </Button>
          </div>
        </Panel>
      </section>
    )
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Environment</p>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <h1 className="truncate text-2xl font-semibold tracking-tight text-ink sm:text-3xl">{envMeta?.display_name ?? env}</h1>
            {headerRole !== null ? (
              <RoleBadge role={headerRole} />
            ) : envMeta !== undefined && Object.keys(envMeta.secrets).length > 0 ? (
              <Badge tone="neutral">scoped</Badge>
            ) : null}
          </div>
          <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
            {envMeta?.description !== undefined && envMeta.description !== ''
              ? envMeta.description
              : creator
                ? 'Create secrets and edit their fields in this environment.'
                : defaultViewer
                  ? 'Reveal secrets in this environment; editing is limited to your editor scopes.'
                  : 'Only secrets bound to you are visible in this environment.'}
          </p>
          {envMeta !== undefined && (
            <div className="mt-3 flex flex-wrap items-center gap-1.5">
              <Badge tone="neutral">slug {envMeta.slug ?? env}</Badge>
              <Badge tone="neutral">{plural(secrets.length, 'secret', 'secrets')}</Badge>
              <Badge tone="neutral">created {relativeTime(envMeta.created_at)}</Badge>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {envNames.length > 1 && (
            <label className="flex items-center gap-1.5 text-2xs text-muted">
              <span className="sr-only">Switch environment</span>
              <Select
                aria-label="Switch environment"
                value={env}
                onChange={(event) => switchEnv(event.target.value)}
                className="h-8 w-28 font-mono text-xs"
              >
                {envNames.map((name) => (
                  <option key={name} value={name}>
                    {data?.envs[name]?.display_name ?? name}
                  </option>
                ))}
              </Select>
            </label>
          )}
          <Button size="sm" onClick={reload} disabled={loading}>
            Refresh
          </Button>
          {creator && (
            <Button variant="primary" onClick={openCreate}>
              <PlusIcon className="h-4 w-4" />
              New secret
            </Button>
          )}
        </div>
      </div>

      {loading && data === null && (
        <div className="mt-6 grid items-start gap-4 xl:grid-cols-[minmax(0,1.02fr)_minmax(380px,0.98fr)]">
          <Panel>
            <PanelHeader title="Secrets" description="Loading…" />
            <ListSkeleton />
          </Panel>
        </div>
      )}

      {envMeta !== undefined && (
        <div className="mt-6 grid items-start gap-4 xl:grid-cols-[minmax(0,1.02fr)_minmax(380px,0.98fr)]">
          <Panel>
            <PanelHeader
              title="Secrets"
              description={
                needle === ''
                  ? `${plural(secrets.length, 'secret', 'secrets')} in ${project}/${env}`
                  : `${visible.length} of ${plural(secrets.length, 'secret', 'secrets')} in ${project}/${env}`
              }
              actions={
                <label className="flex h-8 items-center gap-1.5 rounded-control border border-line bg-surface-muted px-2 text-muted focus-within:border-accent">
                  <SearchIcon className="h-3.5 w-3.5" />
                  <input
                    value={filter}
                    onChange={(event) => {
                      setFilter(event.target.value)
                      setPage(1)
                    }}
                    placeholder="Filter"
                    aria-label="Filter secrets"
                    className="w-24 bg-transparent text-xs text-ink outline-none placeholder:text-muted-2"
                  />
                </label>
              }
            />
            <div className="p-2">
              {secrets.length === 0 && (
                <div className="px-4 py-10 text-center">
                  <p className="text-sm font-medium text-ink">No secrets yet</p>
                  <p className="mx-auto mt-1 max-w-xs text-xs leading-relaxed text-muted">
                    {creator
                      ? 'Create the first secret, then add its fields.'
                      : defaultViewer
                        ? 'This environment has no secrets yet.'
                        : 'No secrets in this environment are visible to you.'}
                  </p>
                  {creator && (
                    <Button variant="primary" size="sm" className="mt-3" onClick={openCreate}>
                      <PlusIcon className="h-3.5 w-3.5" />
                      New secret
                    </Button>
                  )}
                </div>
              )}
              {secrets.length > 0 && visible.length === 0 && (
                <div className="px-4 py-10 text-center">
                  <p className="text-sm font-medium text-ink">No secrets match “{filter}”</p>
                  <button
                    type="button"
                    onClick={() => setFilter('')}
                    className="mt-2 text-xs text-accent-deep underline underline-offset-2"
                  >
                    Clear filter
                  </button>
                </div>
              )}
              {paged.items.map(([secret, summary]) => (
                <SecretRow
                  key={secret}
                  project={project}
                  env={env}
                  secret={secret}
                  summary={summary}
                  role={admin ? 'admin' : roleFor(me, project, env, secret)}
                  selected={secret === selected}
                />
              ))}
              {paged.total > 0 && (
                <Pager
                  page={paged.page}
                  pages={paged.pages}
                  from={paged.from}
                  to={paged.to}
                  total={paged.total}
                  noun="secret"
                  onPage={setPage}
                  className="mx-1 mt-1"
                />
              )}
            </div>
          </Panel>

          {selected !== '' ? (
            selectedMissing ? (
              <Panel>
                <div className="px-6 py-12 text-center">
                  <h2 className="text-base font-semibold text-ink">Secret not found</h2>
                  <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-muted">
                    {selected} is not present in {project}/{env}, or it is not visible to your token.
                  </p>
                  <Button
                    variant="secondary"
                    className="mt-4"
                    onClick={() => navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}`)}
                  >
                    Back to secrets
                  </Button>
                </div>
              </Panel>
            ) : (
              <SecretDetail
                project={project}
                env={env}
                secret={selected}
                summary={envMeta.secrets[selected]}
                role={detailRole}
                envNames={envNames}
                onChanged={invalidate}
                onDeleted={() => {
                  invalidate()
                  navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}`)
                }}
              />
            )
          ) : (
            <Panel className="hidden xl:block">
              <div className="px-6 py-12 text-center">
                <span className="mx-auto grid h-11 w-11 place-items-center rounded-[12px] bg-accent-soft text-accent-deep">
                  <LockIcon className="h-5 w-5" />
                </span>
                <h2 className="mt-3 text-base font-semibold text-ink">Select a secret</h2>
                <p className="mx-auto mt-1 max-w-xs text-sm leading-relaxed text-muted">
                  Choose a secret on the left to reveal, copy or edit its fields.
                </p>
                {creator && (
                  <Button variant="secondary" size="sm" className="mt-4" onClick={openCreate}>
                    <PlusIcon className="h-3.5 w-3.5" />
                    New secret
                  </Button>
                )}
              </div>
            </Panel>
          )}
        </div>
      )}

      <Dialog
        open={creating}
        title="New secret"
        description="Create a named secret with its fields in one revision."
        onClose={closeCreate}
        busy={busy}
        footer={
          <>
            <Button onClick={closeCreate} disabled={busy}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" form="create-secret" disabled={busy || createFields === null}>
              {busy ? 'Creating…' : 'Create secret'}
            </Button>
          </>
        }
      >
        <form id="create-secret" onSubmit={create} className="space-y-3">
          <SlugFields
            kind="secret"
            idPrefix="new-secret"
            displayName={secretDraft.displayName}
            slug={secretDraft.slug}
            onDisplayNameChange={secretDraft.setDisplayName}
            onSlugChange={secretDraft.setSlug}
            onApplySuggestion={(value) => {
              secretDraft.applySlug(value)
              setServerSuggestion(null)
              setCreateError(null)
            }}
            taken={takenSecretSlugs}
            serverSuggestion={serverSuggestion}
            disabled={busy}
            namePlaceholder="Database (production)"
          />
          <div className="pt-1">
            <SecretFieldsEditor initialFields={{}} onChange={setCreateFields} hint="new secret" disabled={busy} />
          </div>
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

import { useEffect, useId, useState, type FormEvent } from 'react'
import { ApiError, api, describeError, type CreatedIdentity, type Identity } from '../api'
import ConfirmDialog from '../components/ConfirmDialog'
import TokenDialog from '../components/TokenDialog'
import UsersPanel from '../components/UsersPanel'
import { ErrorState } from '../components/States'
import { KeyIcon, PencilIcon, PlusIcon, TrashIcon, XIcon } from '../components/icons'
import {
  Badge,
  Button,
  Dialog,
  IconButton,
  Input,
  Panel,
  PanelHeader,
  RoleBadge,
  Select,
  cx,
} from '../components/ui'
import { expiresSoon, expiryLabel, initials, plural } from '../format'
import { useApi } from '../hooks/useApi'
import { invalidate } from '../refresh'

type Scope = 'project' | 'env' | 'secret'

interface BindingRow {
  scope: Scope
  project: string
  env: string
  secret: string
  role: 'viewer' | 'editor'
}

interface FormError {
  code: string
  message: string
  action: string
}

function rowsFromBindings(bindings: Record<string, string>): BindingRow[] {
  return Object.entries(bindings)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([scope, role]) => {
      const parts = scope.split('/')
      const normalized = role === 'editor' ? ('editor' as const) : ('viewer' as const)
      if (parts.length === 3) {
        return { scope: 'secret' as const, project: parts[0], env: parts[1], secret: parts[2], role: normalized }
      }
      if (parts.length === 2) {
        return { scope: 'env' as const, project: parts[0], env: parts[1], secret: '', role: normalized }
      }
      return { scope: 'project' as const, project: parts[0], env: '', secret: '', role: normalized }
    })
}

function BindingChip({ scope, role }: { scope: string; role: string }) {
  return (
    <span
      title={`${scope}: ${role}`}
      className="inline-flex max-w-[190px] items-center gap-1 rounded-md bg-surface-muted px-1.5 py-0.5 font-mono text-[10px] text-muted"
    >
      <span className="truncate">{scope}</span>
      <b className="shrink-0 font-semibold text-accent-deep">{role}</b>
    </span>
  )
}

function SecretInput({
  id,
  project,
  env,
  value,
  onChange,
  disabled,
}: {
  id: string
  project: string
  env: string
  value: string
  onChange: (value: string) => void
  disabled: boolean
}) {
  const listId = useId()
  const [secrets, setSecrets] = useState<string[]>([])

  useEffect(() => {
    const trimmed = project.trim()
    const trimmedEnv = env.trim()
    if (trimmed === '' || trimmedEnv === '') {
      setSecrets([])
      return
    }
    let cancelled = false
    const timer = window.setTimeout(() => {
      api
        .project(trimmed)
        .then((detail) => {
          if (!cancelled) {
            const secrets = detail.envs[trimmedEnv]?.secrets ?? {}
            setSecrets(Object.keys(secrets).sort((a, b) => a.localeCompare(b)))
          }
        })
        .catch(() => {
          if (!cancelled) {
            setSecrets([])
          }
        })
    }, 200)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [project, env])

  return (
    <>
      <Input
        id={id}
        list={listId}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder="database"
        autoComplete="off"
        spellCheck={false}
        disabled={disabled}
        className="font-mono text-xs"
      />
      <datalist id={listId}>
        {secrets.map((secret) => (
          <option key={secret} value={secret} />
        ))}
      </datalist>
    </>
  )
}

function EnvInput({
  id,
  project,
  value,
  onChange,
  disabled,
}: {
  id: string
  project: string
  value: string
  onChange: (value: string) => void
  disabled: boolean
}) {
  const listId = useId()
  const [envs, setEnvs] = useState<string[]>([])

  useEffect(() => {
    const trimmed = project.trim()
    if (trimmed === '') {
      setEnvs([])
      return
    }
    let cancelled = false
    const timer = window.setTimeout(() => {
      api
        .project(trimmed)
        .then((detail) => {
          if (!cancelled) {
            setEnvs(Object.keys(detail.envs).sort((a, b) => a.localeCompare(b)))
          }
        })
        .catch(() => {
          if (!cancelled) {
            setEnvs([])
          }
        })
    }, 200)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [project])

  return (
    <>
      <Input
        id={id}
        list={listId}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder="dev"
        autoComplete="off"
        spellCheck={false}
        disabled={disabled}
        className="font-mono text-xs"
      />
      <datalist id={listId}>
        {envs.map((env) => (
          <option key={env} value={env} />
        ))}
      </datalist>
    </>
  )
}

function AccessTabs({
  tab,
  onChange,
  usersAvailable,
}: {
  tab: 'identities' | 'users'
  onChange: (tab: 'identities' | 'users') => void
  usersAvailable: boolean
}) {
  if (!usersAvailable) {
    return null
  }
  return (
    <div role="tablist" aria-label="Access section" className="mt-4 inline-flex rounded-control bg-surface-muted p-1">
      <button
        type="button"
        role="tab"
        aria-selected={tab === 'identities'}
        onClick={() => onChange('identities')}
        className={`rounded-control px-3 py-1.5 text-xs font-medium transition-colors ${
          tab === 'identities' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'
        }`}
      >
        Identities
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={tab === 'users'}
        onClick={() => onChange('users')}
        className={`rounded-control px-3 py-1.5 text-xs font-medium transition-colors ${
          tab === 'users' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'
        }`}
      >
        Users
      </button>
    </div>
  )
}

export default function Access() {
  const { data, error, loading, reload } = useApi(() => api.identities(), [])
  const projects = useApi(() => api.projects(), [])
  const methods = useApi(() => api.authMethods(), [])
  const [tab, setTab] = useState<'identities' | 'users'>('identities')
  const usersAvailable = (methods.data?.methods ?? []).includes('password')
  const [name, setName] = useState('')
  const [admin, setAdmin] = useState(false)
  const [defaultViewer, setDefaultViewer] = useState(false)
  const [expiry, setExpiry] = useState('')
  const [rows, setRows] = useState<BindingRow[]>([])
  const [editing, setEditing] = useState<Identity | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<FormError | null>(null)
  const [created, setCreated] = useState<CreatedIdentity | null>(null)
  const [rotating, setRotating] = useState<Identity | null>(null)
  const [rotateBusy, setRotateBusy] = useState(false)
  const [rotateError, setRotateError] = useState<string | null>(null)
  const [revoking, setRevoking] = useState<Identity | null>(null)
  const [revokeBusy, setRevokeBusy] = useState(false)
  const [revokeError, setRevokeError] = useState<string | null>(null)

  const adminCount = data === null ? 0 : data.filter((identity) => identity.admin).length

  function addRow() {
    setRows((current) => [...current, { scope: 'project', project: '', env: '', secret: '', role: 'viewer' }])
  }

  function updateRow(index: number, patch: Partial<BindingRow>) {
    setRows((current) => current.map((row, i) => (i === index ? { ...row, ...patch } : row)))
  }

  function removeRow(index: number) {
    setRows((current) => current.filter((_, i) => i !== index))
  }

  function resetForm() {
    setName('')
    setAdmin(false)
    setDefaultViewer(false)
    setExpiry('')
    setRows([])
    setEditing(null)
    setFormError(null)
  }

  function openCreate() {
    resetForm()
    setFormOpen(true)
  }

  function closeForm() {
    if (busy) {
      return
    }
    setFormOpen(false)
    resetForm()
  }

  function startEdit(identity: Identity) {
    setName(identity.name)
    setAdmin(identity.admin)
    setDefaultViewer(identity.default_viewer === true)
    setExpiry('')
    setRows(rowsFromBindings(identity.bindings))
    setEditing(identity)
    setFormError(null)
    setFormOpen(true)
  }

  function bindingsObject(): Record<string, string> {
    const out: Record<string, string> = {}
    for (const row of rows) {
      const project = row.project.trim()
      const env = row.env.trim()
      const secret = row.secret.trim()
      if (project === '') {
        throw new Error('Every binding needs a project.')
      }
      if (row.scope !== 'project' && env === '') {
        throw new Error(`Binding ${project} needs an environment name.`)
      }
      if (row.scope === 'secret' && secret === '') {
        throw new Error(`Binding ${project}/${env} needs a secret name.`)
      }
      const key =
        row.scope === 'secret'
          ? `${project}/${env}/${secret}`
          : row.scope === 'env'
            ? `${project}/${env}`
            : project
      if (Object.prototype.hasOwnProperty.call(out, key)) {
        throw new Error(`Binding ${key} is duplicated.`)
      }
      out[key] = row.role
    }
    return out
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (name.trim() === '') {
      setFormError({ code: 'invalid_argument', message: 'Enter an identity name.', action: '' })
      return
    }
    let bindings: Record<string, string>
    try {
      bindings = bindingsObject()
    } catch (reason) {
      setFormError({
        code: 'invalid_argument',
        message: reason instanceof Error ? reason.message : 'Invalid binding.',
        action: '',
      })
      return
    }
    setBusy(true)
    setFormError(null)
    const expiresIn = expiry === '' ? undefined : Number(expiry)
    try {
      if (editing !== null) {
        await api.updateIdentity(editing.id, name.trim(), admin, defaultViewer, bindings, expiresIn)
      } else {
        const identity = await api.createIdentity(name.trim(), admin, defaultViewer, bindings, expiresIn)
        setCreated(identity)
      }
      setFormOpen(false)
      resetForm()
      invalidate()
    } catch (reason) {
      const described = describeError(reason)
      setFormError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
        action: described.action,
      })
    } finally {
      setBusy(false)
    }
  }

  function closeRotate() {
    setRotating(null)
    setRotateError(null)
    setRotateBusy(false)
  }

  async function confirmRotate() {
    if (rotating === null) {
      return
    }
    setRotateBusy(true)
    setRotateError(null)
    try {
      const rotated = await api.rotateIdentity(rotating.id)
      closeRotate()
      setCreated(rotated)
      invalidate()
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setRotateError(`${code}${described.message} ${described.action}`.trim())
      setRotateBusy(false)
    }
  }

  function closeRevoke() {
    setRevoking(null)
    setRevokeError(null)
    setRevokeBusy(false)
  }

  async function confirmRevoke() {
    if (revoking === null) {
      return
    }
    setRevokeBusy(true)
    setRevokeError(null)
    try {
      await api.deleteIdentity(revoking.id)
      closeRevoke()
      invalidate()
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setRevokeError(`${code}${described.message} ${described.action}`.trim())
      setRevokeBusy(false)
    }
  }

  if (tab === 'users' && usersAvailable) {
    return (
      <section>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Workspace</p>
            <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Access</h1>
            <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
              Local accounts for people, linked one-to-one to identities. Bindings and tokens stay on the identity.
            </p>
          </div>
        </div>
        <AccessTabs tab={tab} onChange={setTab} usersAvailable={usersAvailable} />
        <div className="mt-4">
          <UsersPanel />
        </div>
      </section>
    )
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Workspace</p>
          <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Access</h1>
          <p className="mt-2 max-w-xl text-sm leading-relaxed text-muted">
            Bind an identity to a whole project or to one secret. Grants are additive and the stronger role wins; there is
            no per-field access.
          </p>
        </div>
        <Button variant="primary" onClick={openCreate}>
          <PlusIcon className="h-4 w-4" />
          New identity
        </Button>
      </div>

      <AccessTabs tab={tab} onChange={setTab} usersAvailable={usersAvailable} />

      <TokenDialog identity={created} onClose={() => setCreated(null)} />

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {(data !== null || loading) && (
        <div className="mt-6 grid items-start gap-4 xl:grid-cols-[minmax(0,1.4fr)_minmax(300px,0.6fr)]">
          <Panel>
            <PanelHeader
              title="Identities"
              description={
                data === null
                  ? 'Loading…'
                  : `${plural(data.length, 'identity', 'identities')}${
                      adminCount > 0 ? ` · ${plural(adminCount, 'admin', 'admins')}` : ''
                    }`
              }
              actions={
                <Button size="sm" variant="ghost" onClick={reload} disabled={loading}>
                  Refresh
                </Button>
              }
            />
            {data === null && (
              <div className="divide-y divide-line" aria-hidden="true">
                {[0, 1, 2].map((index) => (
                  <div key={index} className="flex animate-pulse items-center gap-3 px-4 py-3">
                    <span className="h-8 w-8 rounded-[9px] bg-surface-muted" />
                    <span className="grid flex-1 gap-2">
                      <span className="h-2.5 w-28 rounded bg-surface-muted" />
                      <span className="h-2 w-20 rounded bg-surface-muted" />
                    </span>
                  </div>
                ))}
              </div>
            )}
            {data !== null && data.length === 0 && (
              <div className="px-6 py-10 text-center">
                <p className="text-sm font-medium text-ink">No identities yet</p>
                <p className="mx-auto mt-1 max-w-xs text-xs leading-relaxed text-muted">
                  Create a scoped identity, then store its one-time token.
                </p>
                <Button variant="primary" size="sm" className="mt-3" onClick={openCreate}>
                  <PlusIcon className="h-3.5 w-3.5" />
                  New identity
                </Button>
              </div>
            )}
            {data !== null && data.length > 0 && (
              <div className="divide-y divide-line">
                {data.map((identity) => (
                  <div key={identity.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                    <span className="grid h-8 w-8 shrink-0 place-items-center rounded-[9px] bg-surface-muted text-[10px] font-bold text-muted">
                      {initials(identity.name)}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-sm font-medium text-ink">{identity.name}</span>
                        {identity.admin && <RoleBadge role="admin" />}
                      </div>
                      <p className="mt-0.5 text-2xs text-muted">
                        Created {new Date(identity.created_at).toLocaleDateString()} ·{' '}
                        {expiryLabel(identity.expires_at, identity.expired)}
                      </p>
                    </div>
                    <div className="flex max-w-full flex-wrap items-center justify-end gap-1">
                      {identity.admin && <Badge tone="accent">global admin</Badge>}
                      {identity.expired && <Badge tone="danger">expired</Badge>}
                      {!identity.expired && expiresSoon(identity.expires_at) && <Badge tone="warn">expires soon</Badge>}
                      {identity.default_viewer === true && !identity.admin && (
                        <Badge tone="info">viewer by default</Badge>
                      )}
                      {Object.entries(identity.bindings)
                        .sort(([a], [b]) => a.localeCompare(b))
                        .map(([scope, role]) => (
                          <BindingChip key={scope} scope={scope} role={role} />
                        ))}
                      {!identity.admin && identity.default_viewer !== true && Object.keys(identity.bindings).length === 0 && (
                        <span className="text-2xs text-muted-2">no bindings</span>
                      )}
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      <IconButton label={`New token for ${identity.name}`} size="sm" onClick={() => setRotating(identity)}>
                        <KeyIcon className="h-4 w-4" />
                      </IconButton>
                      <IconButton label={`Edit ${identity.name}`} size="sm" onClick={() => startEdit(identity)}>
                        <PencilIcon className="h-4 w-4" />
                      </IconButton>
                      <IconButton
                        label={`Revoke ${identity.name}`}
                        size="sm"
                        className="text-danger hover:bg-danger-soft"
                        onClick={() => setRevoking(identity)}
                      >
                        <TrashIcon className="h-4 w-4" />
                      </IconButton>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Panel>

          <Panel>
            <PanelHeader title="How access works" />
            <div className="space-y-3 px-4 py-4 text-xs leading-relaxed text-muted">
              <p>
                A project grant covers every secret in that project. A secret grant exposes only that secret. Grants are
                additive and the stronger role wins.
              </p>
              <p className="rounded-control bg-info-soft px-2.5 py-2 text-2xs text-info">
                <span className="font-semibold">Viewer by default</span> reads and reveals every project; an editor binding
                is the only write override.
              </p>
              <p className="rounded-control bg-warn-soft px-2.5 py-2 text-2xs text-warn">
                <span className="font-semibold">Tokens are hash-only.</span> The UI can show a token only when it is issued.
                To replace a lost token, use the key action on the identity row; the old one stops working immediately.
              </p>
              <div className="space-y-1.5">
                <div className="flex items-center justify-between gap-2 rounded-control bg-surface-muted px-2.5 py-1.5">
                  <span className="font-mono text-2xs text-ink">payments</span>
                  <RoleBadge role="editor" />
                </div>
                <div className="flex items-center justify-between gap-2 rounded-control bg-surface-muted px-2.5 py-1.5">
                  <span className="font-mono text-2xs text-ink">payments/database</span>
                  <RoleBadge role="viewer" />
                </div>
              </div>
              <p className="text-2xs text-muted-2">
                There is no per-field access. Hiding a control is UX; every request is authorized by the backend.
              </p>
            </div>
          </Panel>
        </div>
      )}

      <Dialog
        open={formOpen}
        title={editing !== null ? `Edit ${editing.name}` : 'New identity'}
        description={
          editing !== null
            ? 'Update the bindings for this identity. The token itself does not change.'
            : 'Issue a token bound to a project or to a specific secret. The token is shown once.'
        }
        onClose={closeForm}
        busy={busy}
        width="xl"
        footer={
          <>
            <Button onClick={closeForm} disabled={busy}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" form="identity-form" disabled={busy}>
              {busy ? 'Saving…' : editing !== null ? 'Save changes' : 'Create identity'}
            </Button>
          </>
        }
      >
        <form id="identity-form" onSubmit={submit} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="identity-name" className="mb-1.5 block text-xs font-medium text-ink">
                Name
              </label>
              <Input
                id="identity-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="alice"
                autoComplete="off"
                disabled={busy}
              />
            </div>
            <div className="space-y-2">
              <label
                className={cx(
                  'flex cursor-pointer items-start gap-2 rounded-control border px-3 py-2.5 text-xs text-ink transition-colors',
                  admin ? 'border-accent/40 bg-accent-soft/50' : 'border-line bg-surface-muted',
                )}
              >
                <input
                  type="checkbox"
                  checked={admin}
                  onChange={(event) => {
                    const next = event.target.checked
                    setAdmin(next)
                    if (next) {
                      setDefaultViewer(false)
                    }
                  }}
                  disabled={busy}
                  className="mt-0.5 h-4 w-4 accent-accent"
                />
                <span>Global admin — manages identities and every project</span>
              </label>
              <label
                className={cx(
                  'flex items-start gap-2 rounded-control border px-3 py-2.5 text-xs text-ink transition-colors',
                  admin
                    ? 'cursor-not-allowed border-line bg-surface-muted opacity-60'
                    : defaultViewer
                      ? 'cursor-pointer border-accent/40 bg-accent-soft/50'
                      : 'cursor-pointer border-line bg-surface-muted',
                )}
              >
                <input
                  type="checkbox"
                  checked={defaultViewer}
                  onChange={(event) => {
                    const next = event.target.checked
                    setDefaultViewer(next)
                    if (next) {
                      setAdmin(false)
                    }
                  }}
                  disabled={busy || admin}
                  className="mt-0.5 h-4 w-4 accent-accent"
                />
                <span>
                  <span className="block font-medium">Viewer on all projects</span>
                  <span className="mt-0.5 block text-muted">
                    Reads and reveals every secret; editor bindings are the only write access.
                  </span>
                </span>
              </label>
            </div>
          </div>

          <div className="max-w-xs">
            <label htmlFor="identity-expiry" className="mb-1.5 block text-xs font-medium text-ink">
              Expiry
            </label>
            <Select id="identity-expiry" value={expiry} onChange={(event) => setExpiry(event.target.value)} disabled={busy}>
              <option value="">{editing !== null ? 'Keep current expiry' : 'Default (90 days)'}</option>
              <option value="2592000">30 days</option>
              <option value="7776000">90 days</option>
              <option value="31536000">1 year</option>
              <option value="0">Never expires</option>
            </Select>
            <p className="mt-1 text-2xs leading-snug text-muted">
              {editing !== null
                ? 'Leave on “Keep current” to preserve the existing expiry.'
                : 'New tokens expire after 90 days unless you choose otherwise.'}
            </p>
          </div>

          {defaultViewer && (
            <p role="note" className="rounded-control border border-warn/30 bg-warn-soft px-2.5 py-2 text-xs leading-snug text-warn">
              This identity can reveal every secret in the workspace. Add editor bindings only where it may change values.
            </p>
          )}

          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-ink">Bindings</span>
              <Button type="button" variant="ghost" size="sm" onClick={addRow} disabled={busy}>
                <PlusIcon className="h-3.5 w-3.5" />
                Add binding
              </Button>
            </div>
            <p className="mt-0.5 text-2xs leading-snug text-muted">
              {defaultViewer
                ? 'Add editor bindings for the projects or secrets this identity may change.'
                : 'Leave empty for an identity that can sign in but cannot read any secret.'}
            </p>
            {rows.length === 0 && <p className="mt-2 text-xs text-muted">No bindings.</p>}
            <div className="mt-2 space-y-2">
              {rows.map((row, index) => (
                <div
                  key={index}
                  className={cx(
                    'grid gap-2',
                    row.scope === 'secret'
                      ? 'sm:grid-cols-[112px_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_104px_auto]'
                      : row.scope === 'env'
                        ? 'sm:grid-cols-[112px_minmax(0,1fr)_minmax(0,1fr)_104px_auto]'
                        : 'sm:grid-cols-[112px_minmax(0,1fr)_104px_auto]',
                  )}
                >
                  <label htmlFor={`binding-scope-${index}`} className="sr-only">
                    Scope
                  </label>
                  <Select
                    id={`binding-scope-${index}`}
                    value={row.scope}
                    onChange={(event) => {
                      const scope: Scope =
                        event.target.value === 'secret' ? 'secret' : event.target.value === 'env' ? 'env' : 'project'
                      updateRow(index, { scope })
                    }}
                    disabled={busy}
                  >
                    <option value="project">project</option>
                    <option value="env">environment</option>
                    <option value="secret">secret</option>
                  </Select>
                  <label htmlFor={`binding-project-${index}`} className="sr-only">
                    Project
                  </label>
                  <Input
                    id={`binding-project-${index}`}
                    list="binding-projects"
                    value={row.project}
                    onChange={(event) => updateRow(index, { project: event.target.value })}
                    placeholder="payments"
                    autoComplete="off"
                    spellCheck={false}
                    disabled={busy}
                    className="font-mono text-xs"
                  />
                  {row.scope !== 'project' && (
                    <>
                      <label htmlFor={`binding-env-${index}`} className="sr-only">
                        Environment
                      </label>
                      <EnvInput
                        id={`binding-env-${index}`}
                        project={row.project}
                        value={row.env}
                        onChange={(next) => updateRow(index, { env: next })}
                        disabled={busy}
                      />
                    </>
                  )}
                  {row.scope === 'secret' && (
                    <>
                      <label htmlFor={`binding-secret-${index}`} className="sr-only">
                        Secret
                      </label>
                      <SecretInput
                        id={`binding-secret-${index}`}
                        project={row.project}
                        env={row.env}
                        value={row.secret}
                        onChange={(next) => updateRow(index, { secret: next })}
                        disabled={busy}
                      />
                    </>
                  )}
                  <label htmlFor={`binding-role-${index}`} className="sr-only">
                    Role
                  </label>
                  <Select
                    id={`binding-role-${index}`}
                    value={row.role}
                    onChange={(event) =>
                      updateRow(index, { role: event.target.value === 'editor' ? 'editor' : 'viewer' })
                    }
                    disabled={busy}
                  >
                    <option value="viewer">viewer</option>
                    <option value="editor">editor</option>
                  </Select>
                  <IconButton
                    label={`Remove binding ${index + 1}`}
                    size="sm"
                    className="text-danger hover:bg-danger-soft"
                    onClick={() => removeRow(index)}
                    disabled={busy}
                  >
                    <XIcon className="h-3.5 w-3.5" />
                  </IconButton>
                </div>
              ))}
            </div>
            <datalist id="binding-projects">
              {(projects.data ?? []).map((project) => (
                <option key={project.name} value={project.name} />
              ))}
            </datalist>
            <p className="mt-2 text-2xs text-muted-2">
              Start typing to pick an existing project, environment or secret; a new name can still be entered.
            </p>
          </div>

          {formError !== null && (
            <div role="alert" className="rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
              <p>
                <span className="font-mono">{formError.code}</span> {formError.message}
              </p>
              {formError.action !== '' && <p className="mt-1 text-danger/80">{formError.action}</p>}
            </div>
          )}
        </form>
      </Dialog>

      <ConfirmDialog
        open={revoking !== null}
        title={`Revoke ${revoking?.name ?? ''}?`}
        description="The token stops working on every node immediately. This cannot be undone."
        confirmLabel="Revoke token"
        busy={revokeBusy}
        error={revokeError}
        onConfirm={confirmRevoke}
        onCancel={closeRevoke}
      />

      <ConfirmDialog
        open={rotating !== null}
        title={`Issue a new token for ${rotating?.name ?? ''}?`}
        description="The current token stops working immediately. The new token is shown once and cannot be retrieved later."
        confirmLabel="Issue new token"
        busy={rotateBusy}
        error={rotateError}
        onConfirm={confirmRotate}
        onCancel={closeRotate}
      />
    </section>
  )
}

import { useMemo, useState, type FormEvent } from 'react'
import { ApiError, api, describeError, type Identity, type User } from '../api'
import ConfirmDialog from './ConfirmDialog'
import TempPasswordDialog, { type TempPassword } from './TempPasswordDialog'
import { ErrorState } from './States'
import { KeyIcon, PlusIcon, TrashIcon } from './icons'
import { Badge, Button, Dialog, Input, Panel, PanelHeader, Select, cx } from './ui'
import { useApi } from '../hooks/useApi'
import { invalidate } from '../refresh'

interface UserFormError {
  code: string
  message: string
}

export default function UsersPanel() {
  const users = useApi(() => api.users(), [])
  const identities = useApi(() => api.identities(), [])
  const [createOpen, setCreateOpen] = useState(false)
  const [username, setUsername] = useState('')
  const [mode, setMode] = useState<'new' | 'existing'>('new')
  const [identityID, setIdentityID] = useState('')
  const [admin, setAdmin] = useState(false)
  const [defaultViewer, setDefaultViewer] = useState(false)
  const [formError, setFormError] = useState<UserFormError | null>(null)
  const [busy, setBusy] = useState(false)
  const [temp, setTemp] = useState<TempPassword | null>(null)
  const [resetting, setResetting] = useState<User | null>(null)
  const [revoking, setRevoking] = useState<User | null>(null)
  const [actionBusy, setActionBusy] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [toggleError, setToggleError] = useState<string | null>(null)

  const identityNames = useMemo(() => {
    const map = new Map<string, Identity>()
    for (const identity of identities.data ?? []) {
      map.set(identity.id, identity)
    }
    return map
  }, [identities.data])

  const linked = useMemo(() => {
    const set = new Set<string>()
    for (const user of users.data ?? []) {
      set.add(user.identity_id)
    }
    return set
  }, [users.data])

  function openCreate() {
    setUsername('')
    setMode('new')
    setIdentityID('')
    setAdmin(false)
    setDefaultViewer(false)
    setFormError(null)
    setCreateOpen(true)
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setFormError(null)
    try {
      const created =
        mode === 'new'
          ? await api.createUser(username.trim(), {
              identity: { name: username.trim(), admin, default_viewer: defaultViewer && !admin },
            })
          : await api.createUser(username.trim(), { identityId: identityID })
      setCreateOpen(false)
      setTemp({ username: created.user.username, password: created.temporary_password })
      invalidate()
    } catch (reason) {
      const description = describeError(reason)
      setFormError({ code: reason instanceof ApiError ? reason.code : 'error', message: description.message })
    } finally {
      setBusy(false)
    }
  }

  async function confirmReset() {
    if (resetting === null) {
      return
    }
    setActionBusy(true)
    setActionError(null)
    try {
      const result = await api.resetUserPassword(resetting.id)
      setResetting(null)
      setTemp({ username: result.user.username, password: result.temporary_password })
      invalidate()
    } catch (reason) {
      setActionError(describeError(reason).message)
    } finally {
      setActionBusy(false)
    }
  }

  async function confirmRevoke() {
    if (revoking === null) {
      return
    }
    setActionBusy(true)
    setActionError(null)
    try {
      await api.revokeUserSessions(revoking.id)
      setRevoking(null)
      invalidate()
    } catch (reason) {
      setActionError(describeError(reason).message)
    } finally {
      setActionBusy(false)
    }
  }

  async function toggleDisabled(user: User) {
    setToggleError(null)
    try {
      await api.updateUser(user.id, { disabled: !user.disabled })
      invalidate()
    } catch (reason) {
      setToggleError(describeError(reason).message)
    }
  }

  if (users.error !== null) {
    return <ErrorState error={users.error} onRetry={users.reload} />
  }

  return (
    <>
      <Panel>
        <PanelHeader
          title="Users"
          description="Local accounts that sign in with a password. Each user is linked to exactly one identity; bindings stay on the identity."
          actions={
            <Button variant="primary" size="sm" onClick={openCreate}>
              <PlusIcon className="h-4 w-4" />
              New user
            </Button>
          }
        />
        {toggleError !== null && (
          <p role="alert" className="border-b border-line px-4 py-2 text-xs text-danger">
            {toggleError}
          </p>
        )}
        {users.loading && users.data === null ? (
          <p className="px-4 py-6 text-sm text-muted">Loading users…</p>
        ) : (users.data ?? []).length === 0 ? (
          <div className="px-4 py-8 text-center">
            <p className="text-sm font-medium text-ink">No users yet</p>
            <p className="mt-1 text-xs text-muted">Create one to let a person sign in with a password instead of a token.</p>
          </div>
        ) : (
          <div className="divide-y divide-line">
            {(users.data ?? []).map((user) => {
              const identity = identityNames.get(user.identity_id)
              return (
                <div key={user.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-medium text-ink">{user.username}</span>
                      {user.disabled && <Badge tone="danger">disabled</Badge>}
                      {user.locked && <Badge tone="warn">locked</Badge>}
                      {user.must_change_password && <Badge tone="warn">must change password</Badge>}
                      {identity === undefined && <Badge tone="warn">identity missing</Badge>}
                    </div>
                    <p className="mt-0.5 text-xs text-muted">
                      {identity?.name ?? user.identity_id}
                      {identity?.kind === 'user' ? ' · user identity' : identity ? ' · token identity' : ''}
                      {user.last_login_at ? ` · last login ${new Date(user.last_login_at).toLocaleString()}` : ' · never signed in'}
                    </p>
                  </div>
                  <div className="flex items-center gap-1">
                    <Button size="sm" variant="ghost" onClick={() => setResetting(user)}>
                      <KeyIcon className="h-3.5 w-3.5" />
                      Reset
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setRevoking(user)}>
                      <TrashIcon className="h-3.5 w-3.5" />
                      Sessions
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      className={user.disabled ? 'text-accent-deep' : 'text-danger'}
                      onClick={() => void toggleDisabled(user)}
                    >
                      {user.disabled ? 'Enable' : 'Disable'}
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
        <p className="border-t border-line px-4 py-2 text-2xs text-muted-2">
          A password login is a bearer session token with a 12-hour lifetime. CLI and CI still use scoped tokens.
        </p>
      </Panel>

      <Dialog
        open={createOpen}
        title="New user"
        description="Create a local account and link it to one identity. The temporary password is shown once."
        onClose={() => setCreateOpen(false)}
        busy={busy}
        footer={
          <>
            <Button onClick={() => setCreateOpen(false)} disabled={busy}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" form="user-form" disabled={busy}>
              {busy ? 'Creating…' : 'Create user'}
            </Button>
          </>
        }
      >
        <form id="user-form" onSubmit={submit} className="space-y-4">
          <div>
            <label htmlFor="user-username" className="mb-1.5 block text-xs font-medium text-ink">
              Username
            </label>
            <Input
              id="user-username"
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              placeholder="alice"
              autoComplete="off"
              disabled={busy}
            />
          </div>

          <div className="grid gap-2 sm:grid-cols-2">
            <label
              className={cx(
                'cursor-pointer rounded-control border px-3 py-2 text-xs',
                mode === 'new' ? 'border-accent/40 bg-accent-soft/50 text-ink' : 'border-line bg-surface-muted text-muted',
              )}
            >
              <input
                type="radio"
                name="identity-mode"
                checked={mode === 'new'}
                onChange={() => setMode('new')}
                disabled={busy}
                className="mr-2 accent-accent"
              />
              Create a new identity
            </label>
            <label
              className={cx(
                'rounded-control border px-3 py-2 text-xs',
                mode === 'existing' ? 'border-accent/40 bg-accent-soft/50 text-ink' : 'border-line bg-surface-muted text-muted',
                (identities.data ?? []).length === 0 && 'opacity-60',
              )}
            >
              <input
                type="radio"
                name="identity-mode"
                checked={mode === 'existing'}
                onChange={() => setMode('existing')}
                disabled={busy || (identities.data ?? []).length === 0}
                className="mr-2 accent-accent"
              />
              Link an existing identity
            </label>
          </div>

          {mode === 'existing' ? (
            <div>
              <label htmlFor="user-identity" className="mb-1.5 block text-xs font-medium text-ink">
                Identity
              </label>
              <Select
                id="user-identity"
                value={identityID}
                onChange={(event) => setIdentityID(event.target.value)}
                disabled={busy}
                required
              >
                <option value="">Choose an identity…</option>
                {(identities.data ?? []).map((identity) => (
                  <option key={identity.id} value={identity.id} disabled={linked.has(identity.id)}>
                    {identity.name}
                    {identity.kind === 'user' ? ' (user)' : ''}
                    {linked.has(identity.id) ? ' — already linked' : ''}
                  </option>
                ))}
              </Select>
              <p className="mt-1 text-2xs text-muted">The identity keeps its existing bindings and, for a token identity, its token.</p>
            </div>
          ) : (
            <div className="space-y-2">
              <label className="flex cursor-pointer items-start gap-2 rounded-control border border-line bg-surface-muted px-3 py-2.5 text-xs text-ink">
                <input
                  type="checkbox"
                  checked={admin}
                  onChange={(event) => {
                    setAdmin(event.target.checked)
                    if (event.target.checked) {
                      setDefaultViewer(false)
                    }
                  }}
                  disabled={busy}
                  className="mt-0.5 h-4 w-4 accent-accent"
                />
                <span>Global admin</span>
              </label>
              <label className="flex cursor-pointer items-start gap-2 rounded-control border border-line bg-surface-muted px-3 py-2.5 text-xs text-ink">
                <input
                  type="checkbox"
                  checked={defaultViewer}
                  onChange={(event) => {
                    setDefaultViewer(event.target.checked)
                    if (event.target.checked) {
                      setAdmin(false)
                    }
                  }}
                  disabled={busy || admin}
                  className="mt-0.5 h-4 w-4 accent-accent"
                />
                <span>Viewer on all projects</span>
              </label>
              <p className="text-2xs text-muted">
                Add project/secret bindings after creation in the Identities tab; the user inherits them immediately.
              </p>
            </div>
          )}

          {formError !== null && (
            <div role="alert" className="rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
              <span className="font-mono">{formError.code}</span> {formError.message}
            </div>
          )}
        </form>
      </Dialog>

      <TempPasswordDialog temp={temp} onClose={() => setTemp(null)} />

      <ConfirmDialog
        open={resetting !== null}
        title={`Reset ${resetting?.username ?? ''}'s password?`}
        description="A new temporary password is generated, active sessions stop working, and the user must change it at the next login."
        confirmLabel="Reset password"
        busy={actionBusy}
        error={actionError}
        onConfirm={confirmReset}
        onCancel={() => {
          setResetting(null)
          setActionError(null)
        }}
      />

      <ConfirmDialog
        open={revoking !== null}
        title={`Revoke ${revoking?.username ?? ''}'s sessions?`}
        description="Every password session token for this user stops working immediately. The account and password stay unchanged."
        confirmLabel="Revoke sessions"
        busy={actionBusy}
        error={actionError}
        onConfirm={confirmRevoke}
        onCancel={() => {
          setRevoking(null)
          setActionError(null)
        }}
      />
    </>
  )
}

import { useState, type FormEvent } from 'react'
import { ApiError, api, describeError, type CreatedIdentity, type Identity } from '../api'
import ConfirmDialog from '../components/ConfirmDialog'
import TokenPanel from '../components/TokenPanel'
import { EmptyState, ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'
import { describeBindings } from '../permissions'

type Scope = 'project' | 'secret'

interface BindingRow {
  scope: Scope
  project: string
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
      const slash = scope.indexOf('/')
      if (slash >= 0) {
        return {
          scope: 'secret' as const,
          project: scope.slice(0, slash),
          secret: scope.slice(slash + 1),
          role: role === 'editor' ? ('editor' as const) : ('viewer' as const),
        }
      }
      return {
        scope: 'project' as const,
        project: scope,
        secret: '',
        role: role === 'editor' ? ('editor' as const) : ('viewer' as const),
      }
    })
}

export default function Access() {
  const { data, error, loading, reload } = useApi(() => api.identities(), [])
  const [name, setName] = useState('')
  const [admin, setAdmin] = useState(false)
  const [rows, setRows] = useState<BindingRow[]>([])
  const [editing, setEditing] = useState<Identity | null>(null)
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<FormError | null>(null)
  const [created, setCreated] = useState<CreatedIdentity | null>(null)
  const [revoking, setRevoking] = useState<Identity | null>(null)
  const [revokeBusy, setRevokeBusy] = useState(false)
  const [revokeError, setRevokeError] = useState<string | null>(null)

  function addRow() {
    setRows((current) => [...current, { scope: 'project', project: '', secret: '', role: 'viewer' }])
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
    setRows([])
    setEditing(null)
    setFormError(null)
  }

  function startEdit(identity: Identity) {
    setName(identity.name)
    setAdmin(identity.admin)
    setRows(rowsFromBindings(identity.bindings))
    setEditing(identity)
    setFormError(null)
    setCreated(null)
  }

  function bindingsObject(): Record<string, string> {
    const out: Record<string, string> = {}
    for (const row of rows) {
      const project = row.project.trim()
      const secret = row.secret.trim()
      if (project === '' && secret === '') {
        continue
      }
      if (project === '') {
        throw new Error('Every binding needs a project.')
      }
      if (row.scope === 'secret' && secret === '') {
        throw new Error(`Binding ${project} needs a secret name.`)
      }
      const key = row.scope === 'secret' ? `${project}/${secret}` : project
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
      setFormError({ code: 'invalid_argument', message: reason instanceof Error ? reason.message : 'Invalid binding.', action: '' })
      return
    }
    setBusy(true)
    setFormError(null)
    try {
      if (editing !== null) {
        await api.updateIdentity(editing.id, name.trim(), admin, bindings)
        resetForm()
        reload()
      } else {
        const identity = await api.createIdentity(name.trim(), admin, bindings)
        setCreated(identity)
        resetForm()
        reload()
      }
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
      reload()
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setRevokeError(`${code}${described.message} ${described.action}`.trim())
      setRevokeBusy(false)
    }
  }

  return (
    <section>
      <h1 className="text-xl font-semibold text-slate-900">Access</h1>
      <p className="mt-1 text-sm text-slate-600">
        Bind an identity to a whole project or to one secret. A secret binding wins only by adding access; the stronger
        role wins. Tokens are shown once.
      </p>

      {created !== null && <TokenPanel token={created.token} name={created.name} onDismiss={() => setCreated(null)} />}

      <form onSubmit={submit} className="mt-4 rounded-lg border border-slate-200 bg-white p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-medium text-slate-900">
            {editing !== null ? `Edit identity ${editing.name}` : 'New identity'}
          </h2>
          {editing !== null && (
            <button type="button" onClick={resetForm} className="text-sm text-slate-600 underline">
              Cancel edit
            </button>
          )}
        </div>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <div>
            <label htmlFor="identity-name" className="block text-sm font-medium text-slate-700">
              Name
            </label>
            <input
              id="identity-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="alice"
              className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm focus:border-slate-500"
            />
          </div>
          <label className="mt-6 flex items-center gap-2 text-sm text-slate-700">
            <input type="checkbox" checked={admin} onChange={(event) => setAdmin(event.target.checked)} />
            Global admin (manages identities and every project)
          </label>
        </div>

        <div className="mt-3">
          <div className="flex items-center justify-between">
            <span className="text-sm font-medium text-slate-700">Bindings</span>
            <button type="button" onClick={addRow} className="text-sm text-slate-700 underline">
              Add binding
            </button>
          </div>
          {rows.length === 0 && <p className="mt-1 text-xs text-slate-500">No bindings; the identity can only sign in.</p>}
          {rows.map((row, index) => (
            <div key={index} className="mt-2 flex flex-wrap items-center gap-2">
              <label htmlFor={`binding-scope-${index}`} className="sr-only">
                Scope
              </label>
              <select
                id={`binding-scope-${index}`}
                value={row.scope}
                onChange={(event) =>
                  updateRow(index, { scope: event.target.value === 'secret' ? 'secret' : 'project' })
                }
                className="rounded-md border border-slate-300 px-3 py-1.5 text-sm focus:border-slate-500"
              >
                <option value="project">project</option>
                <option value="secret">secret</option>
              </select>
              <label htmlFor={`binding-project-${index}`} className="sr-only">
                Project
              </label>
              <input
                id={`binding-project-${index}`}
                value={row.project}
                onChange={(event) => updateRow(index, { project: event.target.value })}
                placeholder="payments"
                className="w-48 rounded-md border border-slate-300 px-3 py-1.5 font-mono text-sm focus:border-slate-500"
              />
              {row.scope === 'secret' && (
                <>
                  <label htmlFor={`binding-secret-${index}`} className="sr-only">
                    Secret
                  </label>
                  <input
                    id={`binding-secret-${index}`}
                    value={row.secret}
                    onChange={(event) => updateRow(index, { secret: event.target.value })}
                    placeholder="database"
                    className="w-48 rounded-md border border-slate-300 px-3 py-1.5 font-mono text-sm focus:border-slate-500"
                  />
                </>
              )}
              <label htmlFor={`binding-role-${index}`} className="sr-only">
                Role
              </label>
              <select
                id={`binding-role-${index}`}
                value={row.role}
                onChange={(event) => updateRow(index, { role: event.target.value === 'editor' ? 'editor' : 'viewer' })}
                className="rounded-md border border-slate-300 px-3 py-1.5 text-sm focus:border-slate-500"
              >
                <option value="viewer">viewer</option>
                <option value="editor">editor</option>
              </select>
              <button type="button" onClick={() => removeRow(index)} className="text-sm text-red-700 underline">
                Remove
              </button>
            </div>
          ))}
        </div>

        {formError !== null && (
          <div role="alert" className="mt-3 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
            <p>
              <span className="font-mono text-xs">{formError.code}</span> {formError.message}
            </p>
            {formError.action !== '' && <p className="mt-1 text-red-700">{formError.action}</p>}
          </div>
        )}

        <div className="mt-3 flex gap-2">
          <button
            type="submit"
            disabled={busy}
            className="rounded-md bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
          >
            {busy ? 'Saving…' : editing !== null ? 'Save changes' : 'Create identity'}
          </button>
        </div>
      </form>

      <div className="mt-6 flex items-center justify-between">
        <h2 className="text-sm font-medium text-slate-900">Identities</h2>
        <button
          type="button"
          onClick={reload}
          disabled={loading}
          className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-60"
        >
          Refresh
        </button>
      </div>

      {error !== null && <ErrorState error={error} onRetry={reload} />}
      {loading && data === null && <Loading />}
      {data !== null && data.length === 0 && !loading && (
        <EmptyState>No scoped identities yet. Create one above.</EmptyState>
      )}

      {data !== null && data.length > 0 && (
        <table className="mt-4 w-full overflow-hidden rounded-lg border border-slate-200 bg-white text-sm">
          <thead className="bg-slate-100 text-left text-slate-600">
            <tr>
              <th className="px-4 py-2 font-medium">Name</th>
              <th className="px-4 py-2 font-medium">Access</th>
              <th className="px-4 py-2 font-medium">Created</th>
              <th className="px-4 py-2 font-medium">
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {data.map((identity) => (
              <tr key={identity.id} className="border-t border-slate-100">
                <td className="px-4 py-2 font-medium text-slate-900">{identity.name}</td>
                <td className="px-4 py-2 font-mono text-xs text-slate-600">
                  {identity.admin ? 'global admin' : describeBindings(identity.bindings)}
                </td>
                <td className="px-4 py-2 text-slate-500">{new Date(identity.created_at).toLocaleString()}</td>
                <td className="px-4 py-2 text-right">
                  <div className="flex justify-end gap-2">
                    <button
                      type="button"
                      onClick={() => startEdit(identity)}
                      className="rounded-md border border-slate-300 px-2 py-1 text-xs hover:bg-slate-100"
                    >
                      Edit
                    </button>
                    <button
                      type="button"
                      onClick={() => setRevoking(identity)}
                      className="rounded-md border border-red-200 px-2 py-1 text-xs text-red-700 hover:bg-red-50"
                    >
                      Revoke
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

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
    </section>
  )
}

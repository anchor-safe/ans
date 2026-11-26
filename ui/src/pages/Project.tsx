import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { ApiError, api, describeError } from '../api'
import { EmptyState, ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'
import { canCreateSecret, canEdit, type MeOutlet } from '../permissions'

export default function Project() {
  const params = useParams()
  const navigate = useNavigate()
  const project = params.project ?? ''
  const outlet = useOutletContext<MeOutlet | undefined>()
  const me = outlet?.me ?? null
  const canCreate = canCreateSecret(me, project)
  const projectEditor = canEdit(me, project)
  const { data, error, loading, reload } = useApi(() => api.project(project), [project])

  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<{ code: string; message: string } | null>(null)

  const secrets = data !== null ? Object.entries(data.secrets).sort(([a], [b]) => a.localeCompare(b)) : []

  async function create(event: FormEvent) {
    event.preventDefault()
    const secret = name.trim()
    if (secret === '') {
      setFormError({ code: 'invalid_argument', message: 'Enter a secret name.' })
      return
    }
    setBusy(true)
    setFormError(null)
    try {
      await api.createSecret(project, secret)
      navigate(`/projects/${encodeURIComponent(project)}/secrets/${encodeURIComponent(secret)}`)
    } catch (reason) {
      const described = describeError(reason)
      setFormError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section>
      <Link to="/projects" className="text-sm text-slate-600 hover:text-slate-900">
        ← Projects
      </Link>
      <div className="mt-2 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">{project}</h1>
          <p className="mt-1 text-sm text-slate-600">
            {projectEditor ? 'You can create secrets and edit their fields.' : 'You can reveal the secrets bound to you.'}
          </p>
        </div>
        <div className="flex items-center gap-3">
          {data !== null && <span className="text-sm text-slate-500">revision {data.revision}</span>}
          <button
            type="button"
            onClick={reload}
            disabled={loading}
            className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-60"
          >
            Refresh
          </button>
        </div>
      </div>

      {canCreate && (
        <form onSubmit={create} className="mt-4 rounded-lg border border-slate-200 bg-white p-4">
          <h2 className="text-sm font-medium text-slate-900">New secret</h2>
          <div className="mt-2 flex flex-wrap items-end gap-2">
            <div>
              <label htmlFor="new-secret" className="block text-sm font-medium text-slate-700">
                Name
              </label>
              <input
                id="new-secret"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="database"
                className="mt-1 w-64 rounded-md border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500"
              />
            </div>
            <button
              type="submit"
              disabled={busy}
              className="rounded-md bg-slate-900 px-3 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
            >
              {busy ? 'Creating…' : 'Create secret'}
            </button>
          </div>
          {formError !== null && (
            <p role="alert" className="mt-2 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
              <span className="font-mono text-xs">{formError.code}</span> {formError.message}
            </p>
          )}
        </form>
      )}

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <Loading />}

      {data !== null && secrets.length === 0 && !loading && (
        <EmptyState>
          {canCreate ? 'This project has no secrets yet. Create one above.' : 'No secrets in this project are visible to you.'}
        </EmptyState>
      )}

      {data !== null && secrets.length > 0 && (
        <table className="mt-4 w-full overflow-hidden rounded-lg border border-slate-200 bg-white text-sm">
          <thead className="bg-slate-100 text-left text-slate-600">
            <tr>
              <th className="px-4 py-2 font-medium">Secret</th>
              <th className="px-4 py-2 font-medium">Fields</th>
              <th className="px-4 py-2 font-medium">Revision</th>
              <th className="px-4 py-2 font-medium">Updated</th>
            </tr>
          </thead>
          <tbody>
            {secrets.map(([secret, summary]) => (
              <tr key={secret} className="border-t border-slate-100">
                <td className="px-4 py-2">
                  <Link
                    to={`/projects/${encodeURIComponent(project)}/secrets/${encodeURIComponent(secret)}`}
                    className="font-mono text-slate-900 underline-offset-2 hover:underline"
                  >
                    {secret}
                  </Link>
                </td>
                <td className="px-4 py-2 text-slate-600">{summary.fields.length}</td>
                <td className="px-4 py-2 text-slate-600">{summary.revision}</td>
                <td className="px-4 py-2 text-slate-500">
                  {summary.updated_at === '' ? '—' : new Date(summary.updated_at).toLocaleString()}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

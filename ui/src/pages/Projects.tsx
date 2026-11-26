import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useOutletContext } from 'react-router-dom'
import { ApiError, api, describeError } from '../api'
import { EmptyState, ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'
import { canCreateProject, type MeOutlet } from '../permissions'

export default function Projects() {
  const navigate = useNavigate()
  const outlet = useOutletContext<MeOutlet | undefined>()
  const admin = canCreateProject(outlet?.me ?? null)
  const { data, error, loading, reload } = useApi(() => api.projects(), [])
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [createError, setCreateError] = useState<{ code: string; message: string } | null>(null)

  async function create(event: FormEvent) {
    event.preventDefault()
    const project = name.trim()
    if (project === '') {
      setCreateError({ code: 'invalid_argument', message: 'Enter a project name.' })
      return
    }
    setBusy(true)
    setCreateError(null)
    try {
      await api.createProject(project)
      navigate(`/projects/${encodeURIComponent(project)}`)
    } catch (reason) {
      const described = describeError(reason)
      setCreateError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">Projects</h1>
          <p className="mt-1 text-sm text-slate-600">Only projects your token can access are listed.</p>
        </div>
        <button
          type="button"
          onClick={reload}
          disabled={loading}
          className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-60"
        >
          Refresh
        </button>
      </div>

      {admin && (
        <form onSubmit={create} className="mt-4 rounded-lg border border-slate-200 bg-white p-4">
          <h2 className="text-sm font-medium text-slate-900">New project</h2>
          <div className="mt-2 flex flex-wrap items-end gap-2">
            <div>
              <label htmlFor="new-project" className="block text-sm font-medium text-slate-700">
                Name
              </label>
              <input
                id="new-project"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="payments"
                className="mt-1 w-64 rounded-md border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500"
              />
            </div>
            <button
              type="submit"
              disabled={busy}
              className="rounded-md bg-slate-900 px-3 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
            >
              {busy ? 'Creating…' : 'Create project'}
            </button>
          </div>
          {createError !== null && (
            <p role="alert" className="mt-2 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
              <span className="font-mono text-xs">{createError.code}</span> {createError.message}
            </p>
          )}
        </form>
      )}

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <Loading />}

      {data !== null && data.length === 0 && !loading && (
        <EmptyState>
          {admin ? 'No projects yet. Create one above to add its first secret.' : 'No projects are visible to this token.'}
        </EmptyState>
      )}

      {data !== null && data.length > 0 && (
        <table className="mt-4 w-full overflow-hidden rounded-lg border border-slate-200 bg-white text-sm">
          <thead className="bg-slate-100 text-left text-slate-600">
            <tr>
              <th className="px-4 py-2 font-medium">Name</th>
              <th className="px-4 py-2 font-medium">Revision</th>
              <th className="px-4 py-2 font-medium">Secrets</th>
            </tr>
          </thead>
          <tbody>
            {data.map((project) => (
              <tr key={project.name} className="border-t border-slate-100">
                <td className="px-4 py-2">
                  <Link
                    to={`/projects/${encodeURIComponent(project.name)}`}
                    className="text-slate-900 underline-offset-2 hover:underline"
                  >
                    {project.name}
                  </Link>
                </td>
                <td className="px-4 py-2 text-slate-600">{project.revision}</td>
                <td className="px-4 py-2 text-slate-600">{project.secret_count}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

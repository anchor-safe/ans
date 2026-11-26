import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { EmptyState, ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'

export default function Projects() {
  const navigate = useNavigate()
  const { data, error, loading, reload } = useApi(() => api.projects(), [])
  const [name, setName] = useState('')

  function open(event: FormEvent) {
    event.preventDefault()
    const project = name.trim()
    if (project !== '') {
      navigate(`/projects/${encodeURIComponent(project)}`)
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

      <form onSubmit={open} className="mt-4 flex gap-2">
        <label htmlFor="project" className="sr-only">
          Project name
        </label>
        <input
          id="project"
          value={name}
          onChange={(event) => setName(event.target.value)}
          placeholder="project name"
          className="w-64 rounded-md border border-slate-300 px-3 py-1.5 text-sm focus:border-slate-500"
        />
        <button type="submit" className="rounded-md bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800">
          Open
        </button>
      </form>

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <Loading />}

      {data !== null && data.length === 0 && !loading && (
        <EmptyState>No projects yet. Open a project name above to add its first field.</EmptyState>
      )}

      {data !== null && data.length > 0 && (
        <table className="mt-4 w-full overflow-hidden rounded-lg border border-slate-200 bg-white text-sm">
          <thead className="bg-slate-100 text-left text-slate-600">
            <tr>
              <th className="px-4 py-2 font-medium">Name</th>
              <th className="px-4 py-2 font-medium">Revision</th>
            </tr>
          </thead>
          <tbody>
            {data.map((project) => (
              <tr key={project.name} className="border-t border-slate-100">
                <td className="px-4 py-2">
                  <Link to={`/projects/${encodeURIComponent(project.name)}`} className="text-slate-900 underline-offset-2 hover:underline">
                    {project.name}
                  </Link>
                </td>
                <td className="px-4 py-2 text-slate-600">{project.revision}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

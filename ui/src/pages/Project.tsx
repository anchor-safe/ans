import { useState } from 'react'
import { Link, useOutletContext, useParams } from 'react-router-dom'
import { ApiError, api, describeError } from '../api'
import ConfirmDialog from '../components/ConfirmDialog'
import FieldForm from '../components/FieldForm'
import SecretField from '../components/SecretField'
import { EmptyState, ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'
import { canEdit, type MeOutlet } from '../permissions'

export default function Project() {
  const params = useParams()
  const project = params.project ?? ''
  const outlet = useOutletContext<MeOutlet | undefined>()
  const editor = canEdit(outlet?.me ?? null, project)
  const { data, error, loading, reload } = useApi(() => api.project(project), [project])

  const [editing, setEditing] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<string | null>(null)
  const [dialogBusy, setDialogBusy] = useState(false)
  const [dialogError, setDialogError] = useState<string | null>(null)

  const fields = data !== null ? Object.keys(data.fields).sort() : []

  function closeDelete() {
    setDeleting(null)
    setDialogError(null)
    setDialogBusy(false)
  }

  async function confirmDelete() {
    if (deleting === null) {
      return
    }
    setDialogBusy(true)
    setDialogError(null)
    try {
      await api.deleteField(project, deleting)
      closeDelete()
      reload()
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setDialogError(`${code}${described.message} ${described.action}`.trim())
      setDialogBusy(false)
    }
  }

  return (
    <section>
      <Link to="/projects" className="text-sm text-slate-600 hover:text-slate-900">
        ← Projects
      </Link>
      <div className="mt-2 flex flex-wrap items-end justify-between gap-2">
        <h1 className="text-xl font-semibold text-slate-900">{project}</h1>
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

      {error !== null && <ErrorState error={error} onRetry={reload} />}

      {loading && data === null && <Loading />}

      {data !== null && fields.length === 0 && !loading && (
        <EmptyState>This project has no fields yet.</EmptyState>
      )}

      {data !== null && fields.length > 0 && (
        <ul className="mt-4 divide-y divide-slate-100 rounded-lg border border-slate-200 bg-white">
          {fields.map((field) => (
            <li key={field} className="p-4">
              <SecretField key={`${field}-${data.revision}`} name={field} onReveal={() => api.field(project, field).then((result) => result.value)} />
              {editor && (
                <div className="mt-2 flex gap-2">
                  <button
                    type="button"
                    onClick={() => setEditing(field)}
                    className="rounded-md border border-slate-300 px-2 py-1 text-xs hover:bg-slate-100"
                  >
                    Replace
                  </button>
                  <button
                    type="button"
                    onClick={() => setDeleting(field)}
                    className="rounded-md border border-red-200 px-2 py-1 text-xs text-red-700 hover:bg-red-50"
                  >
                    Delete
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}

      {editor && data !== null && (
        <div className="mt-4">
          {editing !== null && (
            <button
              type="button"
              onClick={() => setEditing(null)}
              className="mb-2 text-xs text-slate-600 underline"
            >
              Cancel replace
            </button>
          )}
          <FieldForm
            key={editing ?? 'new'}
            project={project}
            initialField={editing ?? ''}
            onSaved={() => {
              setEditing(null)
              reload()
            }}
          />
        </div>
      )}

      <ConfirmDialog
        open={deleting !== null}
        title={`Delete ${deleting ?? ''}?`}
        description="The field and its value are removed from the project. This cannot be undone."
        confirmLabel="Delete field"
        busy={dialogBusy}
        error={dialogError}
        onConfirm={confirmDelete}
        onCancel={closeDelete}
      />
    </section>
  )
}

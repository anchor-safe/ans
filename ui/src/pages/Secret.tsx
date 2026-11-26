import { useState } from 'react'
import { Link, useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { ApiError, api, describeError, type Secret } from '../api'
import ConfirmDialog from '../components/ConfirmDialog'
import SecretForm from '../components/SecretForm'
import { ErrorState, Loading } from '../components/States'
import { useApi } from '../hooks/useApi'
import { canEditSecret, type MeOutlet } from '../permissions'

export default function SecretPage() {
  const params = useParams()
  const navigate = useNavigate()
  const project = params.project ?? ''
  const secret = params.secret ?? ''
  const outlet = useOutletContext<MeOutlet | undefined>()
  const me = outlet?.me ?? null
  const editor = canEditSecret(me, project, secret)

  const meta = useApi(() => api.project(project), [project])
  const summary = meta.data !== null ? meta.data.secrets[secret] : undefined

  const [values, setValues] = useState<Record<string, string> | null>(null)
  const [loadedRevision, setLoadedRevision] = useState<number | null>(null)
  const [revealing, setRevealing] = useState(false)
  const [actionError, setActionError] = useState<{ code: string; message: string; action: string } | null>(null)
  const [message, setMessage] = useState<string | null>(null)

  const [editing, setEditing] = useState(false)
  const [editorFields, setEditorFields] = useState<Record<string, string>>({})
  const [editorRevision, setEditorRevision] = useState(0)

  const [deleting, setDeleting] = useState(false)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  async function fetchSecret(): Promise<Secret> {
    return api.secret(project, secret)
  }

  async function reveal() {
    setRevealing(true)
    setActionError(null)
    setMessage(null)
    try {
      const result = await fetchSecret()
      setValues(result.fields)
      setLoadedRevision(result.revision)
    } catch (reason) {
      const described = describeError(reason)
      setActionError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
        action: described.action,
      })
    } finally {
      setRevealing(false)
    }
  }

  function hide() {
    setValues(null)
    setLoadedRevision(null)
  }

  async function startEdit() {
    setActionError(null)
    setMessage(null)
    try {
      let fields = values
      let revision = loadedRevision
      if (fields === null || revision === null) {
        const result = await fetchSecret()
        fields = result.fields
        revision = result.revision
      }
      setEditorFields(fields)
      setEditorRevision(revision)
      setEditing(true)
    } catch (reason) {
      const described = describeError(reason)
      setActionError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
        action: described.action,
      })
    }
  }

  function onSaved(_projectRevision: number, secretRevision: number) {
    setEditing(false)
    setValues(null)
    setLoadedRevision(null)
    setMessage(`Saved at secret revision ${secretRevision}.`)
    meta.reload()
  }

  async function confirmDelete() {
    setDeleteBusy(true)
    setDeleteError(null)
    try {
      await api.deleteSecret(project, secret)
      navigate(`/projects/${encodeURIComponent(project)}`)
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setDeleteError(`${code}${described.message} ${described.action}`.trim())
      setDeleteBusy(false)
    }
  }

  const visibleFields = values !== null ? Object.keys(values).sort() : summary?.fields.slice().sort() ?? []
  const fields = values !== null ? values : null

  return (
    <section>
      <Link
        to={`/projects/${encodeURIComponent(project)}`}
        className="text-sm text-slate-600 hover:text-slate-900"
      >
        ← {project}
      </Link>
      <div className="mt-2 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">
            <span className="font-mono">{secret}</span>
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            {summary !== undefined
              ? `${summary.fields.length} fields · secret revision ${summary.revision}`
              : 'Secret metadata is unavailable.'}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {values === null ? (
            <button
              type="button"
              onClick={reveal}
              disabled={revealing || summary === undefined}
              className="rounded-md bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
            >
              {revealing ? 'Revealing…' : 'Reveal'}
            </button>
          ) : (
            <button
              type="button"
              onClick={hide}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              Hide
            </button>
          )}
          {editor && summary !== undefined && (
            <button
              type="button"
              onClick={startEdit}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              Edit
            </button>
          )}
          {editor && summary !== undefined && (
            <button
              type="button"
              onClick={() => setDeleting(true)}
              className="rounded-md border border-red-200 px-3 py-1.5 text-sm text-red-700 hover:bg-red-50"
            >
              Delete
            </button>
          )}
        </div>
      </div>

      {message !== null && (
        <p role="status" className="mt-4 rounded-md border border-emerald-200 bg-emerald-50 p-2 text-sm text-emerald-800">
          {message}
        </p>
      )}

      {actionError !== null && (
        <div role="alert" className="mt-4 rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-800">
          <p className="font-medium">
            <span className="font-mono text-xs">{actionError.code}</span> {actionError.message}
          </p>
          <p className="mt-1">{actionError.action}</p>
          <button type="button" onClick={reveal} className="mt-2 underline">
            Retry
          </button>
        </div>
      )}

      {meta.error !== null && <ErrorState error={meta.error} onRetry={meta.reload} />}
      {meta.loading && meta.data === null && <Loading />}

      {meta.data !== null && summary === undefined && (
        <div role="alert" className="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900">
          <p className="font-medium">Secret not found or not visible.</p>
          <p className="mt-1">It may have been deleted, or your token has no binding for it.</p>
          <button type="button" onClick={meta.reload} className="mt-2 underline">
            Refresh
          </button>
        </div>
      )}

      {editing && (
        <SecretForm
          project={project}
          secret={secret}
          revision={editorRevision}
          initialFields={editorFields}
          onSaved={onSaved}
          onCancel={() => setEditing(false)}
        />
      )}

      {!editing && meta.data !== null && summary !== undefined && (
        <div className="mt-4 rounded-lg border border-slate-200 bg-white">
          {visibleFields.length === 0 && <p className="p-4 text-sm text-slate-500">This secret has no fields.</p>}
          {visibleFields.map((name) => (
            <div key={name} className="border-b border-slate-100 p-4 last:border-b-0">
              <div className="flex flex-wrap items-center gap-3">
                <span className="font-mono text-sm text-slate-900">{name}</span>
                {fields === null ? (
                  <span className="font-mono text-sm text-slate-400">••••••••</span>
                ) : (
                  <pre className="min-w-0 flex-1 overflow-auto whitespace-pre-wrap break-all rounded bg-slate-50 p-2 font-mono text-sm text-slate-900">
                    {fields[name]}
                  </pre>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      <ConfirmDialog
        open={deleting}
        title={`Delete ${secret}?`}
        description="The secret and all its fields are removed from the project. This cannot be undone."
        confirmLabel="Delete secret"
        busy={deleteBusy}
        error={deleteError}
        onConfirm={confirmDelete}
        onCancel={() => {
          setDeleting(false)
          setDeleteError(null)
        }}
      />
    </section>
  )
}

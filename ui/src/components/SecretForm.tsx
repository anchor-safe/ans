import { useState, type FormEvent } from 'react'
import { ApiError, api, describeError } from '../api'
import { fieldsToJSON, fieldsToRows, parseFieldsJSON, rowsToFields, type FieldRow } from '../json'
import JsonEditor from './JsonEditor'

export interface SecretFormProps {
  project: string
  secret: string
  revision: number
  initialFields: Record<string, string>
  onSaved: (projectRevision: number, secretRevision: number) => void
  onCancel: () => void
}

type Mode = 'fields' | 'json'

export default function SecretForm({
  project,
  secret,
  revision,
  initialFields,
  onSaved,
  onCancel,
}: SecretFormProps) {
  const [mode, setMode] = useState<Mode>('fields')
  const [rows, setRows] = useState<FieldRow[]>(() => fieldsToRows(initialFields))
  const [jsonText, setJsonText] = useState(() => fieldsToJSON(initialFields))
  const [error, setError] = useState<{ code: string; message: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [pendingRemoved, setPendingRemoved] = useState<string[] | null>(null)
  const [copied, setCopied] = useState(false)

  function switchMode(next: Mode) {
    if (next === mode) {
      return
    }
    setError(null)
    try {
      if (next === 'json') {
        setJsonText(fieldsToJSON(rowsToFields(rows)))
      } else {
        setRows(fieldsToRows(parseFieldsJSON(jsonText)))
      }
      setMode(next)
    } catch (reason) {
      setError({ code: 'invalid_input', message: reason instanceof Error ? reason.message : 'Invalid input.' })
    }
  }

  function currentFields(): Record<string, string> {
    return mode === 'fields' ? rowsToFields(rows) : parseFieldsJSON(jsonText)
  }

  async function save(event: FormEvent, confirmed: boolean) {
    event.preventDefault()
    if (busy) {
      return
    }
    setError(null)
    let fields: Record<string, string>
    try {
      fields = currentFields()
    } catch (reason) {
      setError({ code: 'invalid_input', message: reason instanceof Error ? reason.message : 'Invalid input.' })
      return
    }
    const removed = Object.keys(initialFields).filter((name) => !(name in fields))
    if (!confirmed && removed.length > 0) {
      setPendingRemoved(removed)
      return
    }
    setBusy(true)
    try {
      const result = await api.putSecret(project, secret, revision, fields)
      onSaved(result.project_revision, result.secret_revision)
    } catch (reason) {
      const described = describeError(reason)
      setError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: `${described.message} ${described.action}`.trim(),
      })
    } finally {
      setBusy(false)
    }
  }

  async function copyJSON() {
    try {
      await navigator.clipboard.writeText(jsonText)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError({ code: 'clipboard', message: 'Copy failed; select the JSON and copy it manually.' })
    }
  }

  const visibleRemoved = pendingRemoved !== null

  return (
    <form onSubmit={(event) => save(event, false)} className="mt-4 rounded-lg border border-slate-200 bg-white p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-medium text-slate-900">
          Editing {secret} <span className="font-normal text-slate-500">(revision {revision})</span>
        </h2>
        <div className="flex gap-1" role="tablist" aria-label="Secret editor mode">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'fields'}
            onClick={() => switchMode('fields')}
            className={`rounded-md px-3 py-1 text-sm ${mode === 'fields' ? 'bg-slate-900 text-white' : 'border border-slate-300 hover:bg-slate-100'}`}
          >
            Fields
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'json'}
            onClick={() => switchMode('json')}
            className={`rounded-md px-3 py-1 text-sm ${mode === 'json' ? 'bg-slate-900 text-white' : 'border border-slate-300 hover:bg-slate-100'}`}
          >
            JSON
          </button>
        </div>
      </div>

      {mode === 'fields' ? (
        <div className="mt-3 space-y-2">
          {rows.length === 0 && <p className="text-sm text-slate-500">This secret has no fields.</p>}
          {rows.map((row, index) => (
            <div key={index} className="flex flex-wrap items-center gap-2">
              <label htmlFor={`field-key-${index}`} className="sr-only">
                Field name
              </label>
              <input
                id={`field-key-${index}`}
                value={row.key}
                onChange={(event) =>
                  setRows((current) => current.map((item, i) => (i === index ? { ...item, key: event.target.value } : item)))
                }
                placeholder="password"
                className="w-56 rounded-md border border-slate-300 px-3 py-1.5 font-mono text-sm focus:border-slate-500"
              />
              <label htmlFor={`field-value-${index}`} className="sr-only">
                Field value
              </label>
              <input
                id={`field-value-${index}`}
                type="password"
                autoComplete="off"
                value={row.value}
                onChange={(event) =>
                  setRows((current) => current.map((item, i) => (i === index ? { ...item, value: event.target.value } : item)))
                }
                placeholder="value"
                className="min-w-48 flex-1 rounded-md border border-slate-300 px-3 py-1.5 font-mono text-sm focus:border-slate-500"
              />
              <button
                type="button"
                onClick={() => setRows((current) => current.filter((_, i) => i !== index))}
                className="text-sm text-red-700 underline"
              >
                Remove
              </button>
            </div>
          ))}
          <button
            type="button"
            onClick={() => setRows((current) => [...current, { key: '', value: '' }])}
            className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
          >
            Add field
          </button>
        </div>
      ) : (
        <div className="mt-3">
          <JsonEditor value={jsonText} onChange={setJsonText} />
          <div className="mt-2 flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => switchMode('fields')}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              Apply to fields
            </button>
            <button
              type="button"
              onClick={copyJSON}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              {copied ? 'Copied' : 'Copy JSON'}
            </button>
          </div>
        </div>
      )}

      {error !== null && (
        <div role="alert" className="mt-3 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
          <p>
            <span className="font-mono text-xs">{error.code}</span> {error.message}
          </p>
        </div>
      )}

      {visibleRemoved && pendingRemoved !== null && (
        <div role="alert" className="mt-3 rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
          <p className="font-medium">Saving removes these fields: {pendingRemoved.join(', ')}.</p>
          <div className="mt-2 flex gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={(event) => save(event, true)}
              className="rounded-md bg-red-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-60"
            >
              Save and remove
            </button>
            <button
              type="button"
              onClick={() => setPendingRemoved(null)}
              className="rounded-md border border-amber-400 px-3 py-1.5 text-sm hover:bg-amber-100"
            >
              Cancel
            </button>
          </div>
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <button
          type="submit"
          disabled={busy || visibleRemoved}
          className="rounded-md bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
        >
          {busy ? 'Saving…' : 'Save secret'}
        </button>
        <button
          type="button"
          onClick={onCancel}
          disabled={busy}
          className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-60"
        >
          Cancel
        </button>
        <span className="text-xs text-slate-500">Changes replace all fields in one revision.</span>
      </div>
    </form>
  )
}

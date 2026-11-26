import { useState, type FormEvent } from 'react'
import { ApiError, api, describeError } from '../api'

export interface FieldFormProps {
  project: string
  initialField?: string
  onSaved: (field: string) => void
}

interface FormError {
  code: string
  message: string
  action: string
}

export default function FieldForm({ project, initialField = '', onSaved }: FieldFormProps) {
  const [field, setField] = useState(initialField)
  const [value, setValue] = useState('')
  const [error, setError] = useState<FormError | null>(null)
  const [busy, setBusy] = useState(false)
  const replacing = initialField !== ''

  async function submit(event: FormEvent) {
    event.preventDefault()
    const name = field.trim()
    if (name === '') {
      setError({ code: 'invalid_argument', message: 'Enter a field name.', action: '' })
      return
    }
    setBusy(true)
    setError(null)
    try {
      await api.putField(project, name, value)
      setValue('')
      onSaved(name)
    } catch (reason) {
      const described = describeError(reason)
      setError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
        action: described.action,
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="mt-4 rounded-lg border border-slate-200 bg-white p-4">
      <h2 className="text-sm font-medium text-slate-900">{replacing ? `Replace ${initialField}` : 'Add a field'}</h2>
      <div className="mt-3 grid gap-3 sm:grid-cols-[16rem_1fr]">
        <div>
          <label htmlFor="field-name" className="block text-sm font-medium text-slate-700">
            Field name
          </label>
          <input
            id="field-name"
            value={field}
            readOnly={replacing}
            onChange={(event) => setField(event.target.value)}
            placeholder="db-password"
            className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500 read-only:bg-slate-100"
          />
        </div>
        <div>
          <label htmlFor="field-value" className="block text-sm font-medium text-slate-700">
            Value
          </label>
          <textarea
            id="field-value"
            value={value}
            onChange={(event) => setValue(event.target.value)}
            rows={2}
            placeholder="paste the secret value"
            className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500"
          />
        </div>
      </div>
      {error !== null && (
        <div role="alert" className="mt-3 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
          <p>
            <span className="font-mono text-xs">{error.code}</span> {error.message}
          </p>
          {error.action !== '' && <p className="mt-1 text-red-700">{error.action}</p>}
        </div>
      )}
      <div className="mt-3 flex items-center gap-2">
        <button
          type="submit"
          disabled={busy}
          className="rounded-md bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
        >
          {busy ? 'Saving…' : replacing ? 'Replace value' : 'Save field'}
        </button>
        <span className="text-xs text-slate-500">Existing values are never shown here.</span>
      </div>
    </form>
  )
}

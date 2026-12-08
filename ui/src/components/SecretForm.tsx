import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, api, describeError } from '../api'
import { fieldsToJSON, fieldsToRows, parseFieldsJSON, rowsToFields, type FieldRow } from '../json'
import { CheckIcon, CopyIcon, EyeIcon, EyeOffIcon, PlusIcon, XIcon } from './icons'
import JsonEditor from './JsonEditor'
import { Button, IconButton, Input, cx } from './ui'

export interface SecretFormProps {
  project: string
  secret: string
  revision: number
  initialFields: Record<string, string>
  onSaved: (projectRevision: number, secretRevision: number) => void
  onCancel: () => void
}

type Mode = 'fields' | 'json'

function Tab({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={cx(
        'rounded-[7px] px-2.5 py-1 text-xs font-medium transition-colors',
        active ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink',
      )}
    >
      {children}
    </button>
  )
}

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
  const [showValues, setShowValues] = useState(true)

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
    <form onSubmit={(event) => save(event, false)} className="mt-1">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div role="tablist" aria-label="Secret editor mode" className="inline-flex rounded-control bg-surface-muted p-0.5">
          <Tab active={mode === 'fields'} onClick={() => switchMode('fields')}>
            Fields
          </Tab>
          <Tab active={mode === 'json'} onClick={() => switchMode('json')}>
            JSON
          </Tab>
        </div>
        <span className="font-mono text-2xs text-muted-2">editing revision {revision}</span>
      </div>

      {mode === 'fields' ? (
        <div className="mt-3 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-2xs text-muted">Values are visible while editing; saving masks them again.</p>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-pressed={showValues}
              onClick={() => setShowValues((value) => !value)}
            >
              {showValues ? <EyeOffIcon className="h-3.5 w-3.5" /> : <EyeIcon className="h-3.5 w-3.5" />}
              {showValues ? 'Hide values' : 'Show values'}
            </Button>
          </div>
          {rows.length === 0 && <p className="py-2 text-xs text-muted">This secret has no fields.</p>}
          {rows.map((row, index) => (
            <div key={index} className="grid grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)_auto] items-center gap-2">
              <label htmlFor={`field-key-${index}`} className="sr-only">
                Field name
              </label>
              <Input
                id={`field-key-${index}`}
                value={row.key}
                onChange={(event) =>
                  setRows((current) => current.map((item, i) => (i === index ? { ...item, key: event.target.value } : item)))
                }
                placeholder="password"
                className="font-mono text-xs"
              />
              <label htmlFor={`field-value-${index}`} className="sr-only">
                Field value
              </label>
              <Input
                id={`field-value-${index}`}
                type={showValues ? 'text' : 'password'}
                autoComplete="off"
                value={row.value}
                onChange={(event) =>
                  setRows((current) => current.map((item, i) => (i === index ? { ...item, value: event.target.value } : item)))
                }
                placeholder="value"
                className="font-mono text-xs"
              />
              <IconButton
                label={`Remove ${row.key === '' ? 'field' : row.key}`}
                size="sm"
                className="text-danger hover:bg-danger-soft"
                onClick={() => setRows((current) => current.filter((_, i) => i !== index))}
              >
                <XIcon className="h-3.5 w-3.5" />
              </IconButton>
            </div>
          ))}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setRows((current) => [...current, { key: '', value: '' }])}
          >
            <PlusIcon className="h-3.5 w-3.5" />
            Add field
          </Button>
        </div>
      ) : (
        <div className="mt-3">
          <JsonEditor value={jsonText} onChange={setJsonText} />
          <div className="mt-2 flex flex-wrap gap-2">
            <Button type="button" size="sm" onClick={() => switchMode('fields')}>
              Apply to fields
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={copyJSON}>
              {copied ? <CheckIcon className="h-3.5 w-3.5 text-accent" /> : <CopyIcon className="h-3.5 w-3.5" />}
              {copied ? 'Copied' : 'Copy JSON'}
            </Button>
          </div>
        </div>
      )}

      {error !== null && (
        <div role="alert" className="mt-3 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          <p>
            <span className="font-mono">{error.code}</span> {error.message}
          </p>
        </div>
      )}

      {visibleRemoved && pendingRemoved !== null && (
        <div role="alert" className="mt-3 rounded-control border border-warn/30 bg-warn-soft p-3 text-xs text-warn">
          <p className="font-medium">Saving removes these fields: {pendingRemoved.join(', ')}.</p>
          <div className="mt-2 flex gap-2">
            <Button
              type="button"
              size="sm"
              variant="dangerSolid"
              disabled={busy}
              onClick={(event) => save(event, true)}
            >
              Save and remove
            </Button>
            <Button type="button" size="sm" variant="secondary" onClick={() => setPendingRemoved(null)}>
              Cancel
            </Button>
          </div>
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-line pt-3">
        <Button type="submit" variant="primary" disabled={busy || visibleRemoved}>
          {busy ? 'Saving…' : 'Save secret'}
        </Button>
        <Button type="button" onClick={onCancel} disabled={busy}>
          Cancel
        </Button>
        <span className="ml-auto text-2xs text-muted">Replaces all fields in one revision.</span>
      </div>
    </form>
  )
}

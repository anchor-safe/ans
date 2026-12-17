import { useEffect, useRef, useState, type ChangeEvent, type ReactNode } from 'react'
import { fieldsToJSON, fieldsToRows, parseFieldsJSON, rowsToFields, structuredJson, type FieldRow } from '../json'
import { parseSecretImport } from '../secretFormats'
import { summarizeJson, type JsonArray, type JsonObject } from '../jsonTree'
import { CheckIcon, CopyIcon, EyeIcon, EyeOffIcon, PencilIcon, PlusIcon, XIcon } from './icons'
import JsonEditor from './JsonEditor'
import JsonFieldEditor from './JsonFieldEditor'
import JsonValueView from './JsonValueView'
import { Button, IconButton, Input, cx } from './ui'

type Mode = 'fields' | 'json'

export interface SecretFieldsEditorProps {
  initialFields: Record<string, string>
  onChange: (fields: Record<string, string> | null) => void
  hint?: ReactNode
  disabled?: boolean
}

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

export default function SecretFieldsEditor({ initialFields, onChange, hint, disabled = false }: SecretFieldsEditorProps) {
  const [mode, setMode] = useState<Mode>('fields')
  const [rows, setRows] = useState<FieldRow[]>(() => fieldsToRows(initialFields))
  const [jsonText, setJsonText] = useState(() => fieldsToJSON(initialFields))
  const [error, setError] = useState<{ code: string; message: string } | null>(null)
  const [copied, setCopied] = useState(false)
  const [showValues, setShowValues] = useState(true)
  const [jsonEdit, setJsonEdit] = useState<number | null>(null)
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const onChangeRef = useRef(onChange)

  useEffect(() => {
    onChangeRef.current = onChange
  }, [onChange])

  useEffect(() => {
    try {
      const fields = mode === 'fields' ? rowsToFields(rows) : parseFieldsJSON(jsonText)
      setError(null)
      onChangeRef.current(fields)
    } catch (reason) {
      setError({ code: 'invalid_input', message: reason instanceof Error ? reason.message : 'Invalid input.' })
      onChangeRef.current(null)
    }
  }, [mode, rows, jsonText])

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

  async function copyJSON() {
    try {
      await navigator.clipboard.writeText(jsonText)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError({ code: 'clipboard', message: 'Copy failed; select the JSON and copy it manually.' })
    }
  }

  async function importFile(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (file === undefined) {
      return
    }
    try {
      const text = await file.text()
      const imported = parseSecretImport(file.name, text)
      setError(null)
      setRows(fieldsToRows(imported))
      setJsonText(fieldsToJSON(imported))
    } catch (reason) {
      setError({
        code: 'invalid_import',
        message: reason instanceof Error ? reason.message : 'Could not import the file.',
      })
    }
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div role="tablist" aria-label="Secret editor mode" className="inline-flex rounded-control bg-surface-muted p-0.5">
            <Tab active={mode === 'fields'} onClick={() => switchMode('fields')}>
              Fields
            </Tab>
            <Tab active={mode === 'json'} onClick={() => switchMode('json')}>
              JSON
            </Tab>
          </div>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={disabled}
            title="Replace current fields from a .env or JSON file"
            onClick={() => fileInputRef.current?.click()}
          >
            Import file
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept=".env,.json,application/json,text/plain"
            aria-label="Import secret file"
            className="sr-only"
            disabled={disabled}
            onChange={importFile}
          />
        </div>
        {hint !== undefined && <span className="font-mono text-2xs text-muted-2">{hint}</span>}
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
              disabled={disabled}
              onClick={() => setShowValues((value) => !value)}
            >
              {showValues ? <EyeOffIcon className="h-3.5 w-3.5" /> : <EyeIcon className="h-3.5 w-3.5" />}
              {showValues ? 'Hide values' : 'Show values'}
            </Button>
          </div>
          {rows.length === 0 && <p className="py-2 text-xs text-muted">This secret has no fields.</p>}
          {rows.map((row, index) => {
            const structured = structuredJson(row.value)
            const structuredValue = structured === undefined ? undefined : (structured as JsonObject | JsonArray)
            return (
              <div key={index}>
                <div className="grid grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)_auto] items-center gap-2">
                  <label htmlFor={`field-key-${index}`} className="sr-only">
                    Field name
                  </label>
                  <Input
                    id={`field-key-${index}`}
                    value={row.key}
                    disabled={disabled}
                    onChange={(event) =>
                      setRows((current) => current.map((item, i) => (i === index ? { ...item, key: event.target.value } : item)))
                    }
                    placeholder="password"
                    className="font-mono text-xs"
                  />
                  {structuredValue === undefined ? (
                    <>
                      <label htmlFor={`field-value-${index}`} className="sr-only">
                        Field value
                      </label>
                      <Input
                        id={`field-value-${index}`}
                        type={showValues ? 'text' : 'password'}
                        autoComplete="off"
                        value={row.value}
                        disabled={disabled}
                        onChange={(event) =>
                          setRows((current) => current.map((item, i) => (i === index ? { ...item, value: event.target.value } : item)))
                        }
                        placeholder="value"
                        className="font-mono text-xs"
                      />
                    </>
                  ) : (
                    <button
                      type="button"
                      disabled={disabled}
                      aria-label={`Edit JSON value for ${row.key === '' ? 'field' : row.key}`}
                      onClick={() => setJsonEdit(index)}
                      className="flex h-9 w-full items-center justify-between gap-2 rounded-control border border-line-strong bg-surface px-2.5 text-left font-mono text-xs text-ink transition hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-60"
                    >
                      <span>JSON · {summarizeJson(structuredValue)}</span>
                      <PencilIcon className="h-3.5 w-3.5 shrink-0 text-muted" />
                    </button>
                  )}
                  <IconButton
                    label={`Remove ${row.key === '' ? 'field' : row.key}`}
                    size="sm"
                    className="text-danger hover:bg-danger-soft"
                    disabled={disabled}
                    onClick={() => setRows((current) => current.filter((_, i) => i !== index))}
                  >
                    <XIcon className="h-3.5 w-3.5" />
                  </IconButton>
                </div>
                {showValues && structuredValue !== undefined && (
                  <div className="mt-1 pl-1">
                    <JsonValueView text={row.value} />
                  </div>
                )}
              </div>
            )
          })}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => setRows((current) => [...current, { key: '', value: '' }])}
          >
            <PlusIcon className="h-3.5 w-3.5" />
            Add field
          </Button>
          <p className="text-2xs text-muted-2">Field names use letters, digits, dots, dashes or underscores. Use JSON for nested values.</p>
        </div>
      ) : (
        <div className="mt-3">
          <JsonEditor value={jsonText} onChange={setJsonText} />
          <div className="mt-2 flex flex-wrap gap-2">
            <Button type="button" size="sm" disabled={disabled} onClick={() => switchMode('fields')}>
              Apply to fields
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={disabled} onClick={copyJSON}>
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

      {jsonEdit !== null && rows[jsonEdit] !== undefined && (
        <JsonFieldEditor
          open
          field={rows[jsonEdit].key}
          value={rows[jsonEdit].value}
          disabled={disabled}
          onClose={() => setJsonEdit(null)}
          onApply={(next) => {
            setRows((current) => current.map((item, i) => (i === jsonEdit ? { ...item, value: next } : item)))
            setJsonEdit(null)
          }}
        />
      )}
    </div>
  )
}

import { useEffect, useState, type ReactNode } from 'react'
import {
  convertType,
  isStructured,
  jsonType,
  nextKey,
  parseStructuredJson,
  summarizeJson,
  validateJsonValue,
  type JsonArray,
  type JsonObject,
  type JsonType,
  type JsonValue,
} from '../jsonTree'
import { EyeIcon, EyeOffIcon, PlusIcon, XIcon } from './icons'
import { Button, Dialog, IconButton, Input, Select, Textarea, cx } from './ui'

type Mode = 'tree' | 'raw'

const TYPES: JsonType[] = ['string', 'number', 'boolean', 'null', 'object', 'array']

function ModeTab({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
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

function TypeSelect({
  value,
  onChange,
  root = false,
  disabled = false,
}: {
  value: JsonValue
  onChange: (value: JsonValue) => void
  root?: boolean
  disabled?: boolean
}) {
  const types = root ? (['object', 'array'] as JsonType[]) : TYPES
  return (
    <div className="w-24 shrink-0">
      <Select
        value={jsonType(value)}
        disabled={disabled}
        aria-label="Value type"
        className="text-xs"
        onChange={(event) => onChange(convertType(value, event.target.value as JsonType))}
      >
        {types.map((type) => (
          <option key={type} value={type}>
            {type}
          </option>
        ))}
      </Select>
    </div>
  )
}

function KeyInput({
  value,
  taken,
  onCommit,
  disabled = false,
}: {
  value: string
  taken: string[]
  onCommit: (next: string) => void
  disabled?: boolean
}) {
  const [draft, setDraft] = useState(value)

  useEffect(() => {
    setDraft(value)
  }, [value])

  function commit() {
    if (draft === value) {
      return
    }
    if (draft.trim() === '' || taken.includes(draft)) {
      setDraft(value)
      return
    }
    onCommit(draft)
  }

  return (
    <div className="w-32 shrink-0">
      <Input
        value={draft}
        disabled={disabled}
        aria-label="JSON key"
        className="font-mono text-xs"
        onChange={(event) => setDraft(event.target.value)}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault()
            commit()
            event.currentTarget.blur()
          }
        }}
      />
    </div>
  )
}

function NumberInput({
  value,
  onChange,
  disabled = false,
}: {
  value: number
  onChange: (value: number) => void
  disabled?: boolean
}) {
  const [draft, setDraft] = useState(String(value))
  const [focused, setFocused] = useState(false)

  useEffect(() => {
    if (!focused) {
      setDraft(String(value))
    }
  }, [value, focused])

  function commit() {
    const parsed = Number(draft)
    if (draft.trim() !== '' && Number.isFinite(parsed)) {
      if (parsed !== value) {
        onChange(parsed)
      }
      setDraft(String(parsed))
      return
    }
    setDraft(String(value))
  }

  return (
    <Input
      value={draft}
      disabled={disabled}
      inputMode="decimal"
      aria-label="Number value"
      className="font-mono text-xs"
      onChange={(event) => {
        setDraft(event.target.value)
        const parsed = Number(event.target.value)
        if (event.target.value.trim() !== '' && Number.isFinite(parsed)) {
          onChange(parsed)
        }
      }}
      onFocus={() => setFocused(true)}
      onBlur={() => {
        setFocused(false)
        commit()
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter') {
          event.preventDefault()
          commit()
          event.currentTarget.blur()
        }
      }}
    />
  )
}

function ValueControl({
  value,
  onChange,
  hidden,
  disabled,
}: {
  value: JsonValue
  onChange: (value: JsonValue) => void
  hidden: boolean
  disabled: boolean
}) {
  switch (jsonType(value)) {
    case 'string':
      return (
        <Input
          type={hidden ? 'password' : 'text'}
          value={value as string}
          disabled={disabled}
          autoComplete="off"
          aria-label="String value"
          className="font-mono text-xs"
          onChange={(event) => onChange(event.target.value)}
        />
      )
    case 'number':
      return <NumberInput value={value as number} disabled={disabled} onChange={onChange} />
    case 'boolean':
      return (
        <div className="w-24">
          <Select
            value={String(value)}
            disabled={disabled}
            aria-label="Boolean value"
            className="text-xs"
            onChange={(event) => onChange(event.target.value === 'true')}
          >
            <option value="true">true</option>
            <option value="false">false</option>
          </Select>
        </div>
      )
    case 'null':
      return <span className="text-xs text-muted-2">null</span>
    default:
      return <span className="text-xs text-muted-2">{summarizeJson(value as JsonObject | JsonArray)}</span>
  }
}

function JsonChildren({
  value,
  onChange,
  hidden,
  disabled,
}: {
  value: JsonObject | JsonArray
  onChange: (value: JsonObject | JsonArray) => void
  hidden: boolean
  disabled: boolean
}) {
  if (Array.isArray(value)) {
    return (
      <div className="space-y-2">
        {value.map((item, index) => (
          <div key={index} className="rounded-control border border-line p-2">
            <div className="flex flex-wrap items-start gap-2">
              <span className="grid h-8 w-8 shrink-0 place-items-center font-mono text-2xs text-muted">[{index}]</span>
              <TypeSelect value={item} disabled={disabled} onChange={(next) => onChange(value.map((current, i) => (i === index ? next : current)))} />
              <div className="min-w-0 flex-1">
                <ValueControl value={item} hidden={hidden} disabled={disabled} onChange={(next) => onChange(value.map((current, i) => (i === index ? next : current)))} />
              </div>
              <IconButton
                label={`Remove item ${index}`}
                size="sm"
                disabled={disabled}
                className="text-danger hover:bg-danger-soft"
                onClick={() => onChange(value.filter((_, i) => i !== index))}
              >
                <XIcon className="h-3.5 w-3.5" />
              </IconButton>
            </div>
            {isStructured(item) && (
              <div className="mt-2 border-l border-line pl-2">
                <JsonChildren value={item} hidden={hidden} disabled={disabled} onChange={(next) => onChange(value.map((current, i) => (i === index ? next : current)))} />
              </div>
            )}
          </div>
        ))}
        <Button type="button" variant="ghost" size="sm" disabled={disabled} onClick={() => onChange([...value, ''])}>
          <PlusIcon className="h-3.5 w-3.5" />
          Add item
        </Button>
      </div>
    )
  }

  const keys = Object.keys(value)
  return (
    <div className="space-y-2">
      {keys.map((key) => (
        <div key={key} className="rounded-control border border-line p-2">
          <div className="flex flex-wrap items-start gap-2">
            <KeyInput
              value={key}
              taken={keys.filter((candidate) => candidate !== key)}
              disabled={disabled}
              onCommit={(next) => {
                const renamed: JsonObject = {}
                for (const candidate of keys) {
                  renamed[candidate === key ? next : candidate] = value[candidate]
                }
                onChange(renamed)
              }}
            />
            <TypeSelect value={value[key]} disabled={disabled} onChange={(next) => onChange({ ...value, [key]: next })} />
            <div className="min-w-0 flex-1">
              <ValueControl value={value[key]} hidden={hidden} disabled={disabled} onChange={(next) => onChange({ ...value, [key]: next })} />
            </div>
            <IconButton
              label={`Remove ${key}`}
              size="sm"
              disabled={disabled}
              className="text-danger hover:bg-danger-soft"
              onClick={() => {
                const next = { ...value }
                delete next[key]
                onChange(next)
              }}
            >
              <XIcon className="h-3.5 w-3.5" />
            </IconButton>
          </div>
          {isStructured(value[key]) && (
            <div className="mt-2 border-l border-line pl-2">
              <JsonChildren value={value[key]} hidden={hidden} disabled={disabled} onChange={(next) => onChange({ ...value, [key]: next })} />
            </div>
          )}
        </div>
      ))}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        disabled={disabled}
        onClick={() => {
          const key = nextKey(value)
          onChange({ ...value, [key]: '' })
        }}
      >
        <PlusIcon className="h-3.5 w-3.5" />
        Add key
      </Button>
    </div>
  )
}

function RootEditor({
  value,
  onChange,
  hidden,
  disabled,
}: {
  value: JsonObject | JsonArray
  onChange: (value: JsonObject | JsonArray) => void
  hidden: boolean
  disabled: boolean
}) {
  return (
    <div>
      <div className="flex items-center gap-2">
        <TypeSelect
          root
          value={value}
          disabled={disabled}
          onChange={(next) => {
            if (isStructured(next)) {
              onChange(next)
            }
          }}
        />
        <span className="text-xs text-muted">{summarizeJson(value)}</span>
      </div>
      <div className="mt-2">
        <JsonChildren value={value} hidden={hidden} disabled={disabled} onChange={onChange} />
      </div>
    </div>
  )
}

export interface JsonFieldEditorProps {
  open: boolean
  field: string
  value: string
  disabled?: boolean
  onApply: (value: string) => void
  onClose: () => void
}

export default function JsonFieldEditor({ open, field, value, disabled = false, onApply, onClose }: JsonFieldEditorProps) {
  const [mode, setMode] = useState<Mode>('tree')
  const [tree, setTree] = useState<JsonObject | JsonArray>({})
  const [raw, setRaw] = useState('{}')
  const [hidden, setHidden] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) {
      return
    }
    const parsed = parseStructuredJson(value) ?? {}
    setTree(parsed)
    setRaw(JSON.stringify(parsed, null, 2))
    setMode('tree')
    setHidden(false)
    setError(null)
  }, [open, value])

  function switchMode(next: Mode) {
    if (next === mode) {
      return
    }
    if (next === 'raw') {
      setRaw(JSON.stringify(tree, null, 2))
      setError(null)
      setMode('raw')
      return
    }
    const parsed = parseStructuredJson(raw)
    if (parsed === undefined) {
      setError('The JSON must be a valid object or array.')
      return
    }
    setTree(parsed)
    setError(null)
    setMode('tree')
  }

  function changeTree(next: JsonObject | JsonArray) {
    setTree(next)
    setError(null)
  }

  function formatRaw(pretty: boolean) {
    const parsed = parseStructuredJson(raw)
    if (parsed === undefined) {
      setError('The JSON must be a valid object or array.')
      return
    }
    setRaw(JSON.stringify(parsed, null, pretty ? 2 : undefined))
    setError(null)
  }

  function apply() {
    if (mode === 'raw') {
      const parsed = parseStructuredJson(raw)
      if (parsed === undefined) {
        setError('The JSON must be a valid object or array.')
        return
      }
      onApply(raw.trim())
      return
    }
    const validation = validateJsonValue(tree)
    if (validation !== null) {
      setError(validation)
      return
    }
    onApply(JSON.stringify(tree))
  }

  return (
    <Dialog
      open={open}
      title={`Edit JSON · ${field || 'field'}`}
      description="Edit this field as a JSON object or array. The stored value stays a string."
      width="lg"
      onClose={onClose}
      footer={
        <>
          <Button type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button type="button" variant="primary" disabled={disabled || error !== null} onClick={apply}>
            Apply
          </Button>
        </>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div role="tablist" aria-label="JSON editor mode" className="inline-flex rounded-control bg-surface-muted p-0.5">
          <ModeTab active={mode === 'tree'} onClick={() => switchMode('tree')}>
            Tree
          </ModeTab>
          <ModeTab active={mode === 'raw'} onClick={() => switchMode('raw')}>
            Raw
          </ModeTab>
        </div>
        {mode === 'tree' ? (
          <Button type="button" variant="ghost" size="sm" aria-pressed={hidden} disabled={disabled} onClick={() => setHidden((current) => !current)}>
            {hidden ? <EyeIcon className="h-3.5 w-3.5" /> : <EyeOffIcon className="h-3.5 w-3.5" />}
            {hidden ? 'Show values' : 'Hide values'}
          </Button>
        ) : (
          <span className="text-2xs text-muted">Raw JSON is shown as-is.</span>
        )}
      </div>

      {mode === 'tree' ? (
        <div className="mt-3">
          <RootEditor value={tree} hidden={hidden} disabled={disabled} onChange={changeTree} />
        </div>
      ) : (
        <div className="mt-3">
          <div className="flex gap-1.5">
            <Button type="button" size="sm" disabled={disabled} onClick={() => formatRaw(true)}>
              Format
            </Button>
            <Button type="button" size="sm" disabled={disabled} onClick={() => formatRaw(false)}>
              Minify
            </Button>
          </div>
          <Textarea
            value={raw}
            disabled={disabled}
            rows={14}
            spellCheck={false}
            aria-label="Raw JSON"
            className="mt-2 bg-surface-muted"
            onChange={(event) => {
              const text = event.target.value
              setRaw(text)
              setError(parseStructuredJson(text) === undefined ? 'The JSON must be a valid object or array.' : null)
            }}
          />
        </div>
      )}

      {error !== null && (
        <p role="alert" className="mt-3 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          {error}
        </p>
      )}
    </Dialog>
  )
}

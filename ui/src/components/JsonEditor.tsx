import { Textarea } from './ui'

export interface JsonEditorProps {
  value: string
  onChange: (value: string) => void
  error?: string | null
}

export default function JsonEditor({ value, onChange, error = null }: JsonEditorProps) {
  return (
    <div>
      <label htmlFor="secret-json" className="block text-xs font-medium text-ink">
        Secret JSON
      </label>
      <p id="secret-json-help" className="mt-1 text-2xs leading-snug text-muted">
        One object mapping field names to values. Strings stay strings; numbers, booleans, objects, arrays and null are stored as their JSON text. Apply it to switch to field rows, or save directly.
      </p>
      <Textarea
        id="secret-json"
        aria-describedby="secret-json-help"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        rows={12}
        spellCheck={false}
        className="mt-2 bg-surface-muted"
      />
      {error !== null && (
        <p role="alert" className="mt-2 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}

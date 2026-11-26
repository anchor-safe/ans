export interface JsonEditorProps {
  value: string
  onChange: (value: string) => void
  error?: string | null
}

export default function JsonEditor({ value, onChange, error = null }: JsonEditorProps) {
  return (
    <div>
      <label htmlFor="secret-json" className="block text-sm font-medium text-slate-700">
        Secret JSON
      </label>
      <p id="secret-json-help" className="mt-1 text-xs text-slate-500">
        One object mapping field names to string values. Apply it to switch to field rows, or save directly.
      </p>
      <textarea
        id="secret-json"
        aria-describedby="secret-json-help"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        rows={12}
        spellCheck={false}
        className="mt-2 w-full rounded-md border border-slate-300 bg-slate-50 px-3 py-2 font-mono text-sm focus:border-slate-500"
      />
      {error !== null && (
        <p role="alert" className="mt-2 rounded-md border border-red-200 bg-red-50 p-2 text-sm text-red-800">
          {error}
        </p>
      )}
    </div>
  )
}

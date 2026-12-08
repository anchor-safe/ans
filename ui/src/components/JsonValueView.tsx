import { useState } from 'react'
import { structuredJson } from '../json'
import { ChevronDownIcon } from './icons'
import { Badge, cx } from './ui'

export interface JsonValueViewProps {
  text: string
  className?: string
}

function Primitive({ value }: { value: unknown }) {
  if (value === null) {
    return <span className="text-muted-2">null</span>
  }
  if (typeof value === 'string') {
    return <span className="break-all text-ink">{JSON.stringify(value)}</span>
  }
  if (typeof value === 'boolean') {
    return <span className="text-accent-deep">{String(value)}</span>
  }
  if (typeof value === 'number') {
    return <span className="text-accent-deep">{String(value)}</span>
  }
  return <span className="text-ink">{String(value)}</span>
}

function Node({ name, value, depth }: { name?: string; value: unknown; depth: number }) {
  const isObject = value !== null && typeof value === 'object'
  const entries: Array<[string, unknown]> = []
  if (Array.isArray(value)) {
    value.forEach((item, index) => entries.push([String(index), item]))
  } else if (isObject) {
    entries.push(...Object.entries(value as Record<string, unknown>))
  }
  const [open, setOpen] = useState(depth < 2)

  if (!isObject) {
    return (
      <div className="flex gap-1.5 py-0.5 font-mono text-xs leading-relaxed">
        {name !== undefined && <span className="shrink-0 text-muted">{name}:</span>}
        <Primitive value={value} />
      </div>
    )
  }

  const summary = Array.isArray(value) ? `[${entries.length}]` : `{${entries.length}}`
  return (
    <div className="font-mono text-xs leading-relaxed">
      <div className="flex items-center gap-1 py-0.5">
        <button
          type="button"
          onClick={() => setOpen((current) => !current)}
          aria-expanded={open}
          aria-label={`${open ? 'Collapse' : 'Expand'} ${name ?? 'JSON'}`}
          className="grid h-4 w-4 place-items-center rounded text-muted hover:bg-surface hover:text-ink"
        >
          <ChevronDownIcon className={cx('h-3 w-3 transition-transform', !open && '-rotate-90')} />
        </button>
        {name !== undefined && <span className="text-muted">{name}:</span>}
        <span className="text-muted-2">{summary}</span>
      </div>
      {open && entries.length > 0 && (
        <div className="ml-2 border-l border-line pl-2">
          {entries.map(([key, child]) => (
            <Node key={key} name={key} value={child} depth={depth + 1} />
          ))}
        </div>
      )}
      {open && entries.length === 0 && <div className="ml-6 text-muted-2">{Array.isArray(value) ? '[]' : '{}'}</div>}
    </div>
  )
}

// JsonValueView renders object/array fields as an expandable tree and keeps a
// raw toggle for copying or inspecting the original string.
export function JsonValueView({ text, className }: JsonValueViewProps) {
  const parsed = structuredJson(text)
  const [raw, setRaw] = useState(false)

  if (parsed === undefined) {
    return (
      <pre className={cx('min-w-0 overflow-auto whitespace-pre-wrap break-all font-mono text-xs leading-relaxed text-ink', className)}>
        {text}
      </pre>
    )
  }

  return (
    <div className={cx('min-w-0', className)}>
      <div className="flex items-center gap-2">
        <Badge tone="neutral">JSON</Badge>
        <button
          type="button"
          onClick={() => setRaw((current) => !current)}
          className="text-2xs text-muted underline underline-offset-2 hover:text-ink"
        >
          {raw ? 'Tree' : 'Raw'}
        </button>
      </div>
      {raw ? (
        <pre className="mt-1.5 overflow-auto whitespace-pre-wrap break-all font-mono text-xs leading-relaxed text-ink">{text}</pre>
      ) : (
        <div className="mt-1.5 max-h-80 overflow-auto rounded-control border border-line bg-surface-muted p-2">
          <Node value={parsed} depth={0} />
        </div>
      )}
    </div>
  )
}

export default JsonValueView

import { useState } from 'react'
import { describeError } from '../api'

export interface SecretFieldProps {
  name: string
  onReveal: () => Promise<string>
}

export default function SecretField({ name, onReveal }: SecretFieldProps) {
  const [value, setValue] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)

  async function toggle() {
    if (value !== null) {
      setValue(null)
      setCopied(false)
      return
    }
    setBusy(true)
    setError(null)
    try {
      setValue(await onReveal())
    } catch (reason) {
      setError(describeError(reason).message)
    } finally {
      setBusy(false)
    }
  }

  async function copy() {
    if (value === null) {
      return
    }
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError('Copy failed; reveal the value and copy it manually.')
    }
  }

  return (
    <div>
      <div className="flex flex-wrap items-center gap-3">
        <span className="font-mono text-sm text-slate-900">{name}</span>
        <span className="min-w-0 flex-1 font-mono text-sm text-slate-400">
          {value === null ? '••••••••' : 'value revealed below'}
        </span>
        <button
          type="button"
          onClick={toggle}
          disabled={busy}
          className="rounded-md border border-slate-300 px-3 py-1 text-xs hover:bg-slate-100 disabled:opacity-60"
        >
          {busy ? '…' : value === null ? 'Reveal' : 'Hide'}
        </button>
        {value !== null && (
          <button type="button" onClick={copy} className="rounded-md border border-slate-300 px-3 py-1 text-xs hover:bg-slate-100">
            {copied ? 'Copied' : 'Copy'}
          </button>
        )}
      </div>
      {value !== null && (
        <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-slate-50 p-3 text-sm text-slate-900">
          {value}
        </pre>
      )}
      {error !== null && (
        <p role="alert" className="mt-2 text-sm text-red-600">
          {error}
        </p>
      )}
    </div>
  )
}

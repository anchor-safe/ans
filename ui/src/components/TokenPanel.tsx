import { useState } from 'react'

export interface TokenPanelProps {
  token: string
  name: string
  onDismiss: () => void
}

export default function TokenPanel({ token, name, onDismiss }: TokenPanelProps) {
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function copy() {
    try {
      await navigator.clipboard.writeText(token)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError('Copy failed; select the token and copy it manually.')
    }
  }

  return (
    <section className="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4">
      <h2 className="text-sm font-semibold text-amber-900">Token for {name}</h2>
      <p className="mt-1 text-sm text-amber-900">
        This token is shown once and is not stored. Put it in a secret manager now; anyone with it has this identity's access.
      </p>
      <pre className="mt-3 overflow-auto rounded-md border border-amber-200 bg-white p-3 font-mono text-sm text-slate-900">
        {token}
      </pre>
      {error !== null && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {error}
        </p>
      )}
      <div className="mt-3 flex items-center gap-2">
        <button
          type="button"
          onClick={copy}
          className="rounded-md bg-amber-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-amber-800"
        >
          {copied ? 'Copied' : 'Copy token'}
        </button>
        <button type="button" onClick={onDismiss} className="rounded-md border border-amber-400 px-3 py-1.5 text-sm hover:bg-amber-100">
          I stored it
        </button>
      </div>
    </section>
  )
}

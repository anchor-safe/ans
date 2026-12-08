import { useState } from 'react'
import { CheckIcon, CopyIcon, XIcon } from './icons'
import { Button, IconButton } from './ui'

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
    <section className="mt-5 rounded-card border border-warn/30 bg-warn-soft p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-warn">Token for {name}</h2>
          <p className="mt-1 max-w-prose text-xs leading-relaxed text-warn/80">
            Shown once and never stored. Put it in a secret manager now; anyone with it has this identity's access.
          </p>
        </div>
        <IconButton label="Dismiss token" size="sm" onClick={onDismiss} className="text-warn hover:bg-warn/10">
          <XIcon className="h-4 w-4" />
        </IconButton>
      </div>
      <div className="mt-3 flex items-center gap-2 rounded-control border border-warn/20 bg-surface px-2 py-1.5">
        <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-xs text-ink">{token}</code>
        <Button size="sm" onClick={copy}>
          {copied ? <CheckIcon className="h-3.5 w-3.5 text-accent" /> : <CopyIcon className="h-3.5 w-3.5" />}
          {copied ? 'Copied' : 'Copy'}
        </Button>
      </div>
      {error !== null && (
        <p role="alert" className="mt-2 text-xs text-danger">
          {error}
        </p>
      )}
      <div className="mt-3">
        <Button size="sm" variant="primary" onClick={onDismiss}>
          I stored it
        </Button>
      </div>
    </section>
  )
}

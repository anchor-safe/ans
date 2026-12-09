import { useEffect, useState } from 'react'
import type { CreatedIdentity } from '../api'
import { CheckIcon, CopyIcon } from './icons'
import { Button, Dialog } from './ui'

export interface TokenDialogProps {
  identity: CreatedIdentity | null
  onClose: () => void
}

// TokenDialog is intentionally non-dismissible: the token exists only in this
// response, so the user must acknowledge that they stored it.
export default function TokenDialog({ identity, onClose }: TokenDialogProps) {
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setCopied(false)
    setError(null)
  }, [identity])

  async function copy() {
    if (identity === null) {
      return
    }
    try {
      await navigator.clipboard.writeText(identity.token)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError('Copy failed; select the token and copy it manually.')
    }
  }

  return (
    <Dialog
      open={identity !== null}
      title={identity === null ? 'Identity token' : `Token for ${identity.name}`}
      onClose={onClose}
      width="lg"
      dismissible={false}
      footer={
        <Button type="button" variant="primary" onClick={onClose}>
          I stored it
        </Button>
      }
    >
      {identity !== null && (
        <>
          <div className="rounded-control border border-warn/30 bg-warn-soft px-3 py-2.5 text-xs leading-relaxed text-warn">
            Shown once and never stored. Copy it now; anyone with it has this identity's access.
          </div>
          <div className="mt-3 flex items-center gap-2 rounded-control border border-line-strong bg-surface px-2 py-1.5">
            <code className="min-w-0 flex-1 select-all overflow-x-auto whitespace-nowrap font-mono text-xs text-ink">
              {identity.token}
            </code>
            <Button type="button" size="sm" onClick={copy}>
              {copied ? <CheckIcon className="h-3.5 w-3.5 text-accent" /> : <CopyIcon className="h-3.5 w-3.5" />}
              {copied ? 'Copied' : 'Copy'}
            </Button>
          </div>
          {error !== null && (
            <p role="alert" className="mt-2 text-xs text-danger">
              {error}
            </p>
          )}
          <p className="mt-3 text-2xs leading-relaxed text-muted">
            If you lose it, issue a new token from the identity row. That invalidates the old one immediately.
          </p>
        </>
      )}
    </Dialog>
  )
}

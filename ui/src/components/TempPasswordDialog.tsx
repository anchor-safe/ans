import { useEffect, useState } from 'react'
import { CheckIcon, CopyIcon } from './icons'
import { Button, Dialog } from './ui'

export interface TempPassword {
  username: string
  password: string
}

export interface TempPasswordDialogProps {
  temp: TempPassword | null
  onClose: () => void
}

// The temporary password exists only in the create/reset response, so the
// dialog is non-dismissible until an admin confirms handover.
export default function TempPasswordDialog({ temp, onClose }: TempPasswordDialogProps) {
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setCopied(false)
    setError(null)
  }, [temp])

  async function copy() {
    if (temp === null) {
      return
    }
    try {
      await navigator.clipboard.writeText(temp.password)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError('Copy failed; select the password and copy it manually.')
    }
  }

  return (
    <Dialog
      open={temp !== null}
      title={temp === null ? 'Temporary password' : `Temporary password for ${temp.username}`}
      onClose={onClose}
      width="lg"
      dismissible={false}
      footer={
        <Button type="button" variant="primary" onClick={onClose}>
          I handed it over
        </Button>
      }
    >
      {temp !== null && (
        <>
          <div className="rounded-control border border-warn/30 bg-warn-soft px-3 py-2.5 text-xs leading-relaxed text-warn">
            Shown once and never stored. The user must change it at the first login.
          </div>
          <div className="mt-3 flex items-center gap-2 rounded-control border border-line-strong bg-surface px-2 py-1.5">
            <code className="min-w-0 flex-1 select-all overflow-x-auto whitespace-nowrap font-mono text-xs text-ink">
              {temp.password}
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
            Send it over a channel you trust. If it is lost, reset the password again; a reset revokes active sessions.
          </p>
        </>
      )}
    </Dialog>
  )
}

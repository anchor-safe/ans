import { useEffect, useRef, type ReactNode } from 'react'
import { Button, Dialog } from './ui'

export interface ConfirmDialogProps {
  open: boolean
  title: string
  description: ReactNode
  confirmLabel?: string
  busy?: boolean
  error?: string | null
  onConfirm: () => void
  onCancel: () => void
}

export default function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = 'Confirm',
  busy = false,
  error = null,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const cancelRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (open) {
      cancelRef.current?.focus()
    }
  }, [open])

  return (
    <Dialog
      open={open}
      title={title}
      onClose={onCancel}
      busy={busy}
      width="sm"
      footer={
        <>
          <Button ref={cancelRef} onClick={onCancel} disabled={busy}>
            Cancel
          </Button>
          <Button variant="dangerSolid" onClick={onConfirm} disabled={busy}>
            {busy ? 'Working…' : confirmLabel}
          </Button>
        </>
      }
    >
      <div className="text-sm leading-relaxed text-muted">{description}</div>
      {error !== null && (
        <p role="alert" className="mt-3 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          {error}
        </p>
      )}
    </Dialog>
  )
}

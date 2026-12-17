import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, api, describeError, type CopySecretResult } from '../api'
import { Button, Dialog, Field, Input, Select } from './ui'

export interface SecretCopyDialogProps {
  open: boolean
  project: string
  env: string
  secret: string
  envNames: string[]
  onClose: () => void
  onCopied: (result: CopySecretResult) => void
}

export default function SecretCopyDialog({
  open,
  project,
  env,
  secret,
  envNames,
  onClose,
  onCopied,
}: SecretCopyDialogProps) {
  const [targetEnv, setTargetEnv] = useState(env)
  const [targetSecret, setTargetSecret] = useState(secret)
  const [overwrite, setOverwrite] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ code: string; message: string; action: string } | null>(null)
  const envKey = envNames.join('\x00')

  useEffect(() => {
    if (!open) {
      return
    }
    const initialEnv = envNames.find((name) => name !== env) ?? env
    setTargetEnv(initialEnv)
    setTargetSecret(secret)
    setOverwrite(false)
    setBusy(false)
    setError(null)
    // envKey tracks content changes without resetting when the parent re-renders.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, env, secret, envKey])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) {
      return
    }
    setBusy(true)
    setError(null)
    try {
      const result = await api.copySecret(project, env, secret, targetEnv, targetSecret.trim(), overwrite)
      onCopied(result)
      onClose()
    } catch (reason) {
      const described = describeError(reason)
      setError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: described.message,
        action: described.action,
      })
    } finally {
      setBusy(false)
    }
  }

  const options = envNames.length > 0 ? envNames : [env]

  return (
    <Dialog
      open={open}
      title={`Copy ${secret}`}
      description={`Copy all fields to another environment or name in ${project}. Values stay server-side.`}
      onClose={onClose}
      busy={busy}
      footer={
        <>
          <Button type="button" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button type="submit" form="secret-copy-form" variant="primary" disabled={busy || targetEnv === '' || targetSecret.trim() === ''}>
            {busy ? 'Copying…' : 'Copy secret'}
          </Button>
        </>
      }
    >
      <form id="secret-copy-form" onSubmit={submit} className="space-y-3">
        <Field label="Target environment" htmlFor="copy-target-env">
          <Select
            id="copy-target-env"
            value={targetEnv}
            disabled={busy}
            onChange={(event) => setTargetEnv(event.target.value)}
          >
            {options.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Target secret" htmlFor="copy-target-secret" hint="All existing fields in the target are replaced.">
          <Input
            id="copy-target-secret"
            value={targetSecret}
            disabled={busy}
            autoComplete="off"
            spellCheck={false}
            onChange={(event) => setTargetSecret(event.target.value)}
            className="font-mono text-xs"
          />
        </Field>
        <label className="flex items-center gap-2 text-xs text-ink">
          <input
            type="checkbox"
            checked={overwrite}
            disabled={busy}
            onChange={(event) => setOverwrite(event.target.checked)}
            className="h-3.5 w-3.5 rounded border-line-strong accent-accent"
          />
          Replace the target if it already exists
        </label>
        {error !== null && (
          <div role="alert" className="rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
            <p>
              <span className="font-mono">{error.code}</span> {error.message}
            </p>
            <p className="mt-1 text-danger/80">{error.action}</p>
          </div>
        )}
      </form>
    </Dialog>
  )
}

import { useState, type FormEvent } from 'react'
import { ApiError, api, describeError } from '../api'
import { useUnsavedChanges } from '../hooks/useUnsavedChanges'
import ConfirmDialog from './ConfirmDialog'
import SecretFieldsEditor from './SecretFieldsEditor'
import { Button } from './ui'

export interface SecretFormProps {
  project: string
  env: string
  secret: string
  revision: number
  initialFields: Record<string, string>
  onSaved: (projectRevision: number, secretRevision: number) => void
  onCancel: () => void
}

function sameFields(a: Record<string, string>, b: Record<string, string>): boolean {
  const aKeys = Object.keys(a)
  const bKeys = Object.keys(b)
  if (aKeys.length !== bKeys.length) {
    return false
  }
  return aKeys.every((key) => Object.prototype.hasOwnProperty.call(b, key) && a[key] === b[key])
}

export default function SecretForm({
  project,
  env,
  secret,
  revision,
  initialFields,
  onSaved,
  onCancel,
}: SecretFormProps) {
  const [fields, setFields] = useState<Record<string, string> | null>(initialFields)
  const [error, setError] = useState<{ code: string; message: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [pendingRemoved, setPendingRemoved] = useState<string[] | null>(null)
  const [discardOpen, setDiscardOpen] = useState(false)
  const dirty = fields === null || !sameFields(fields, initialFields)
  useUnsavedChanges(dirty && !busy)

  async function save(event: FormEvent, confirmed: boolean) {
    event.preventDefault()
    if (busy || fields === null) {
      return
    }
    setError(null)
    const removed = Object.keys(initialFields).filter((name) => !(name in fields))
    if (!confirmed && removed.length > 0) {
      setPendingRemoved(removed)
      return
    }
    setBusy(true)
    try {
      const result = await api.putSecret(project, env, secret, revision, fields)
      onSaved(result.project_revision, result.secret_revision)
    } catch (reason) {
      const described = describeError(reason)
      setError({
        code: reason instanceof ApiError ? reason.code : 'network',
        message: `${described.message} ${described.action}`.trim(),
      })
    } finally {
      setBusy(false)
    }
  }

  const visibleRemoved = pendingRemoved !== null

  return (
    <form onSubmit={(event) => save(event, false)} className="mt-1">
      <SecretFieldsEditor
        initialFields={initialFields}
        onChange={setFields}
        hint={`editing revision ${revision}`}
        disabled={busy}
      />

      {error !== null && (
        <div role="alert" className="mt-3 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          <p>
            <span className="font-mono">{error.code}</span> {error.message}
          </p>
        </div>
      )}

      {visibleRemoved && pendingRemoved !== null && (
        <div role="alert" className="mt-3 rounded-control border border-warn/30 bg-warn-soft p-3 text-xs text-warn">
          <p className="font-medium">Saving removes these fields: {pendingRemoved.join(', ')}.</p>
          <div className="mt-2 flex gap-2">
            <Button
              type="button"
              size="sm"
              variant="dangerSolid"
              disabled={busy}
              onClick={(event) => save(event, true)}
            >
              Save and remove
            </Button>
            <Button type="button" size="sm" variant="secondary" onClick={() => setPendingRemoved(null)}>
              Cancel
            </Button>
          </div>
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-line pt-3">
        <Button type="submit" variant="primary" disabled={busy || fields === null || visibleRemoved}>
          {busy ? 'Saving…' : 'Save secret'}
        </Button>
        <Button
          type="button"
          onClick={() => {
            if (dirty) {
              setDiscardOpen(true)
            } else {
              onCancel()
            }
          }}
          disabled={busy}
        >
          Cancel
        </Button>
        <span className="ml-auto text-2xs text-muted">Replaces all fields in one revision.</span>
      </div>
      <ConfirmDialog
        open={discardOpen}
        title="Discard unsaved changes?"
        description="Your edits to this secret have not been saved. Leaving now will lose them."
        confirmLabel="Discard changes"
        onConfirm={() => {
          setDiscardOpen(false)
          onCancel()
        }}
        onCancel={() => setDiscardOpen(false)}
      />
    </form>
  )
}

import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, api, describeError, type MetadataView, type SecretSummary } from '../api'
import { Button, Dialog, Field, Input, Textarea } from './ui'

export interface SecretMetadataDialogProps {
  open: boolean
  project: string
  env: string
  secret: string
  summary: SecretSummary
  onClose: () => void
  onSaved: (metadata: MetadataView) => void
}

function parseTags(value: string): string[] {
  return value
    .split(/[,\n]/)
    .map((tag) => tag.trim())
    .filter((tag, index, all) => tag !== '' && all.indexOf(tag) === index)
}

export default function SecretMetadataDialog({
  open,
  project,
  env,
  secret,
  summary,
  onClose,
  onSaved,
}: SecretMetadataDialogProps) {
  const [displayName, setDisplayName] = useState('')
  const [description, setDescription] = useState('')
  const [owner, setOwner] = useState('')
  const [tagsInput, setTagsInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ code: string; message: string; action: string } | null>(null)

  useEffect(() => {
    if (!open) {
      return
    }
    setDisplayName(summary.display_name ?? secret)
    setDescription(summary.description ?? '')
    setOwner(summary.owner ?? '')
    setTagsInput((summary.tags ?? []).join(', '))
    setBusy(false)
    setError(null)
  }, [open, secret, summary])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) {
      return
    }
    setBusy(true)
    setError(null)
    try {
      const metadata = await api.updateSecretMetadata(project, env, secret, {
        display_name: displayName.trim(),
        description: description.trim(),
        owner: owner.trim(),
        tags: parseTags(tagsInput),
      })
      onSaved(metadata)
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

  return (
    <Dialog
      open={open}
      title={`Metadata for ${summary.display_name ?? secret}`}
      description="Metadata is value-free and does not change the slug or secret fields."
      onClose={onClose}
      busy={busy}
      footer={
        <>
          <Button type="button" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button type="submit" form="secret-metadata-form" variant="primary" disabled={busy}>
            {busy ? 'Saving…' : 'Save metadata'}
          </Button>
        </>
      }
    >
      <form id="secret-metadata-form" onSubmit={submit} className="space-y-3">
        <Field label="Name" htmlFor="secret-metadata-name" hint="Free-form display name; empty falls back to the slug.">
          <Input
            id="secret-metadata-name"
            value={displayName}
            disabled={busy}
            onChange={(event) => setDisplayName(event.target.value)}
            autoComplete="off"
          />
        </Field>
        <Field label="Description" htmlFor="secret-metadata-description">
          <Textarea
            id="secret-metadata-description"
            value={description}
            disabled={busy}
            onChange={(event) => setDescription(event.target.value)}
            rows={3}
            className="min-h-20"
          />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Owner" htmlFor="secret-metadata-owner" hint="Team or responsible person.">
            <Input
              id="secret-metadata-owner"
              value={owner}
              disabled={busy}
              onChange={(event) => setOwner(event.target.value)}
              autoComplete="off"
            />
          </Field>
          <Field label="Tags" htmlFor="secret-metadata-tags" hint="Comma-separated labels.">
            <Input
              id="secret-metadata-tags"
              value={tagsInput}
              disabled={busy}
              onChange={(event) => setTagsInput(event.target.value)}
              placeholder="postgres, prod"
              autoComplete="off"
            />
          </Field>
        </div>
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

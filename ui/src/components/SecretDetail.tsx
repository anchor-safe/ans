import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError, api, describeError, type SecretSummary } from '../api'
import ConfirmDialog from './ConfirmDialog'
import {
  CheckIcon,
  CopyIcon,
  EyeIcon,
  EyeOffIcon,
  LockIcon,
  PencilIcon,
  TrashIcon,
} from './icons'
import JsonValueView from './JsonValueView'
import SecretForm from './SecretForm'
import { Badge, Button, IconButton, Panel, RoleBadge, cx, type RoleName } from './ui'
import { plural } from '../format'

export interface SecretDetailProps {
  project: string
  env: string
  secret: string
  summary: SecretSummary | undefined
  role: RoleName | null
  onChanged: () => void
  onDeleted: () => void
}

export function SecretDetail({ project, env, secret, summary, role, onChanged, onDeleted }: SecretDetailProps) {
  const navigate = useNavigate()
  const [values, setValues] = useState<Record<string, string> | null>(null)
  const [loadedRevision, setLoadedRevision] = useState<number | null>(null)
  const [revealing, setRevealing] = useState(false)
  const [hiding, setHiding] = useState(false)
  const [actionError, setActionError] = useState<{ code: string; message: string; action: string } | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const [copiedField, setCopiedField] = useState<string | null>(null)
  const [copiedSecret, setCopiedSecret] = useState(false)
  const [copyingField, setCopyingField] = useState<string | null>(null)
  const [copyingSecret, setCopyingSecret] = useState(false)

  const [editing, setEditing] = useState(false)
  const [editorFields, setEditorFields] = useState<Record<string, string>>({})
  const [editorRevision, setEditorRevision] = useState(0)

  const [deleting, setDeleting] = useState(false)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const requestRef = useRef(0)
  const copyRequestRef = useRef(0)
  const timerRef = useRef<number | null>(null)
  const hideTimerRef = useRef<number | null>(null)

  useEffect(() => {
    requestRef.current += 1
    copyRequestRef.current += 1
    setValues(null)
    setLoadedRevision(null)
    setRevealing(false)
    setHiding(false)
    setActionError(null)
    setMessage(null)
    setCopiedField(null)
    setCopiedSecret(false)
    setCopyingField(null)
    setCopyingSecret(false)
    setEditing(false)
    setDeleting(false)
    setDeleteBusy(false)
    setDeleteError(null)
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current)
      hideTimerRef.current = null
    }
  }, [project, env, secret])

  useEffect(
    () => () => {
      requestRef.current += 1
      copyRequestRef.current += 1
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
      if (hideTimerRef.current !== null) {
        window.clearTimeout(hideTimerRef.current)
      }
    },
    [],
  )

  function describe(reason: unknown) {
    const described = describeError(reason)
    return {
      code: reason instanceof ApiError ? reason.code : 'network',
      message: described.message,
      action: described.action,
    }
  }

  async function reveal() {
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current)
      hideTimerRef.current = null
    }
    const request = ++requestRef.current
    setHiding(false)
    setRevealing(true)
    setActionError(null)
    setMessage(null)
    try {
      const result = await api.secret(project, env, secret)
      if (request !== requestRef.current) {
        return
      }
      setValues(result.fields)
      setLoadedRevision(result.revision)
    } catch (reason) {
      if (request === requestRef.current) {
        setActionError(describe(reason))
      }
    } finally {
      if (request === requestRef.current) {
        setRevealing(false)
      }
    }
  }

  function hide() {
    requestRef.current += 1
    setHiding(true)
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current)
    }
    hideTimerRef.current = window.setTimeout(() => {
      setValues(null)
      setLoadedRevision(null)
      setCopiedField(null)
      setMessage(null)
      setHiding(false)
      hideTimerRef.current = null
    }, 150)
  }

  async function startEdit() {
    setActionError(null)
    setMessage(null)
    const request = ++requestRef.current
    try {
      let fields = values
      let revision = loadedRevision
      if (fields === null || revision === null) {
        const result = await api.secret(project, env, secret)
        if (request !== requestRef.current) {
          return
        }
        fields = result.fields
        revision = result.revision
      }
      setEditorFields(fields)
      setEditorRevision(revision)
      setEditing(true)
    } catch (reason) {
      if (request === requestRef.current) {
        setActionError(describe(reason))
      }
    }
  }

  function onSaved(_projectRevision: number, secretRevision: number) {
    setEditing(false)
    setValues(null)
    setLoadedRevision(null)
    setMessage(`Saved at secret revision ${secretRevision}.`)
    onChanged()
  }

  async function writeClipboard(value: string) {
    if (navigator.clipboard?.writeText === undefined) {
      throw new Error('clipboard unavailable')
    }
    await navigator.clipboard.writeText(value)
  }

  function showClipboardError() {
    setActionError({
      code: 'clipboard',
      message: 'Copy failed.',
      action: 'Allow clipboard access in the browser, or use Reveal and copy the value manually.',
    })
  }

  function markCopied(label: string | null, all: boolean) {
    setCopiedField(label)
    setCopiedSecret(all)
    setMessage(all ? 'Copied secret as JSON.' : `Copied ${label}.`)
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
    }
    timerRef.current = window.setTimeout(() => {
      setCopiedField(null)
      setCopiedSecret(false)
      timerRef.current = null
    }, 1500)
  }

  async function copyField(field: string) {
    const request = ++copyRequestRef.current
    setActionError(null)
    setMessage(null)
    setCopiedField(null)
    setCopiedSecret(false)
    setCopyingField(field)
    try {
      let value: string
      if (values !== null) {
        const current = values[field]
        if (current === undefined) {
          return
        }
        value = current
      } else {
        const result = await api.field(project, env, secret, field)
        if (request !== copyRequestRef.current) {
          return
        }
        value = result.value
      }
      try {
        await writeClipboard(value)
      } catch {
        if (request === copyRequestRef.current) {
          showClipboardError()
        }
        return
      }
      if (request !== copyRequestRef.current) {
        return
      }
      markCopied(field, false)
    } catch (reason) {
      if (request === copyRequestRef.current) {
        setActionError(describe(reason))
      }
    } finally {
      if (request === copyRequestRef.current) {
        setCopyingField(null)
      }
    }
  }

  async function copySecret() {
    const request = ++copyRequestRef.current
    setActionError(null)
    setMessage(null)
    setCopiedField(null)
    setCopiedSecret(false)
    setCopyingSecret(true)
    try {
      let fields = values
      if (fields === null) {
        const result = await api.secret(project, env, secret)
        if (request !== copyRequestRef.current) {
          return
        }
        fields = result.fields
      }
      const text = JSON.stringify(fields, null, 2)
      try {
        await writeClipboard(text)
      } catch {
        if (request === copyRequestRef.current) {
          showClipboardError()
        }
        return
      }
      if (request !== copyRequestRef.current) {
        return
      }
      markCopied(null, true)
    } catch (reason) {
      if (request === copyRequestRef.current) {
        setActionError(describe(reason))
      }
    } finally {
      if (request === copyRequestRef.current) {
        setCopyingSecret(false)
      }
    }
  }

  async function confirmDelete() {
    setDeleteBusy(true)
    setDeleteError(null)
    try {
      await api.deleteSecret(project, env, secret)
      onDeleted()
    } catch (reason) {
      const described = describeError(reason)
      const code = reason instanceof ApiError ? `${reason.code}: ` : ''
      setDeleteError(`${code}${described.message} ${described.action}`.trim())
      setDeleteBusy(false)
    }
  }

  if (summary === undefined) {
    return (
      <Panel>
        <div className="border-b border-line px-4 py-3.5">
          <h2 className="truncate font-mono text-lg font-semibold tracking-tight text-ink">{secret}</h2>
          <p className="mt-1 text-xs text-muted">Secret metadata is unavailable.</p>
        </div>
        <div className="px-6 py-10 text-center">
          <h3 className="text-sm font-semibold text-ink">Secret not found or not visible</h3>
          <p className="mx-auto mt-1 max-w-xs text-xs leading-relaxed text-muted">
            It may have been deleted, or your token has no binding for it.
          </p>
          <div className="mt-4 flex justify-center gap-2">
            <Button size="sm" onClick={onChanged}>
              Refresh
            </Button>
            <Button size="sm" variant="primary" onClick={() => navigate(`/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}`)}>
              Back to project
            </Button>
          </div>
        </div>
      </Panel>
    )
  }

  const canEdit = role === 'admin' || role === 'editor'
  const visibleFields = values !== null ? Object.keys(values).sort() : summary.fields.slice().sort()

  return (
    <Panel>
      <div className="border-b border-line px-4 py-3.5">
        <div className="flex items-start gap-3">
          <span className="grid h-9 w-9 shrink-0 place-items-center rounded-[10px] bg-accent-soft text-accent-deep">
            <LockIcon className="h-4 w-4" />
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="truncate font-mono text-lg font-semibold tracking-tight text-ink">{secret}</h2>
            <p className="mt-0.5 text-xs text-muted">{plural(summary.fields.length, 'field', 'fields')} in {project}</p>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <Button size="sm" onClick={copySecret} disabled={copyingSecret}>
              {copiedSecret ? <CheckIcon className="h-3.5 w-3.5 text-accent" /> : <CopyIcon className="h-3.5 w-3.5" />}
              {copyingSecret ? 'Copying…' : 'Copy JSON'}
            </Button>
            {values === null ? (
              <Button size="sm" variant="primary" onClick={reveal} disabled={revealing}>
                <EyeIcon className="h-3.5 w-3.5" />
                {revealing ? 'Revealing…' : 'Reveal'}
              </Button>
            ) : (
              <Button size="sm" onClick={hide}>
                <EyeOffIcon className="h-3.5 w-3.5" />
                Hide
              </Button>
            )}
            {canEdit && (
              <IconButton label="Edit secret" size="sm" onClick={startEdit}>
                <PencilIcon className="h-4 w-4" />
              </IconButton>
            )}
            {canEdit && (
              <IconButton
                label="Delete secret"
                size="sm"
                className="text-danger hover:bg-danger-soft"
                onClick={() => setDeleting(true)}
              >
                <TrashIcon className="h-4 w-4" />
              </IconButton>
            )}
          </div>
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-1.5">
          <Badge tone="neutral">revision {summary.revision}</Badge>
          <Badge tone="neutral">{plural(summary.fields.length, 'field', 'fields')}</Badge>
          {role !== null && <RoleBadge role={role} />}
        </div>
      </div>

      <div className="px-4 py-3">
        {message !== null && (
          <p role="status" className="mb-2 rounded-control border border-accent/25 bg-accent-soft px-2.5 py-2 text-xs text-accent-deep">
            {message}
          </p>
        )}
        {actionError !== null && (
          <div role="alert" className="mb-2 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
            <p>
              <span className="font-mono">{actionError.code}</span> {actionError.message}
            </p>
            <p className="mt-1 text-danger/80">{actionError.action}</p>
            <button
              type="button"
              onClick={() => setActionError(null)}
              className="mt-1.5 underline underline-offset-2"
            >
              Dismiss
            </button>
          </div>
        )}

        {editing ? (
          <SecretForm
            project={project}
            env={env}
            secret={secret}
            revision={editorRevision}
            initialFields={editorFields}
            onSaved={onSaved}
            onCancel={() => setEditing(false)}
          />
        ) : (
          <>
            {visibleFields.length === 0 && <p className="py-6 text-center text-xs text-muted">This secret has no fields.</p>}
            <div className={values === null ? 'secret-masked' : hiding ? 'secret-hiding' : 'secret-revealed'}>
            {visibleFields.map((field) => (
              <div
                key={field}
                className="grid grid-cols-[minmax(80px,0.65fr)_minmax(0,1.35fr)_auto] items-start gap-2 border-b border-line/70 py-2.5 last:border-b-0"
              >
                <span className="truncate py-1 font-mono text-xs text-muted">{field}</span>
                {values === null ? (
                  <span className="py-1 font-mono text-xs tracking-[0.15em] text-muted-2">••••••••</span>
                ) : (
                  <JsonValueView text={values[field]} />
                )}
                <IconButton
                  label={`Copy ${field}`}
                  size="sm"
                  onClick={() => copyField(field)}
                  disabled={copyingField === field}
                  aria-busy={copyingField === field}
                >
                  {copiedField === field ? <CheckIcon className="h-3.5 w-3.5 text-accent" /> : <CopyIcon className="h-3.5 w-3.5" />}
                </IconButton>
              </div>
            ))}
            </div>
            <div className="mt-3 flex items-center justify-between gap-2 border-t border-line pt-2.5 text-2xs text-muted-2">
              <span className="inline-flex items-center gap-1">
                <LockIcon className="h-3 w-3" />
                Encrypted at rest
              </span>
              <span className={cx(values !== null && 'text-accent-deep')}>{values !== null ? 'revealed now' : 'masked'}</span>
            </div>
          </>
        )}
      </div>

      <ConfirmDialog
        open={deleting}
        title={`Delete ${secret}?`}
        description="The secret and all its fields are removed from the project. This cannot be undone."
        confirmLabel="Delete secret"
        busy={deleteBusy}
        error={deleteError}
        onConfirm={confirmDelete}
        onCancel={() => {
          setDeleting(false)
          setDeleteError(null)
        }}
      />
    </Panel>
  )
}

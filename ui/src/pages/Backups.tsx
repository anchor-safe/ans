import { useEffect, useState } from 'react'
import { api, describeError, type BackupObject, type BackupRetention } from '../api'
import { ErrorState } from '../components/States'
import { CloudIcon, KeyIcon, LockIcon } from '../components/icons'
import { Badge, Button, Panel, PanelHeader } from '../components/ui'
import { plural, relativeTime } from '../format'
import { useApi } from '../hooks/useApi'

function formatBytes(size: number): string {
  if (size >= 1 << 30) {
    return `${(size / (1 << 30)).toFixed(1)} GiB`
  }
  if (size >= 1 << 20) {
    return `${(size / (1 << 20)).toFixed(1)} MiB`
  }
  if (size >= 1 << 10) {
    return `${(size / (1 << 10)).toFixed(1)} KiB`
  }
  return `${size} B`
}

function formatNext(value: string | undefined): string {
  if (value === undefined) {
    return 'run not scheduled'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return 'run not scheduled'
  }
  return `${date.toLocaleString('en', {
    timeZone: 'UTC',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })} UTC`
}

function retentionLabel(value: BackupRetention | undefined): string {
  if (value === undefined || !value.enabled) {
    return 'unbounded'
  }
  const parts: string[] = []
  if (value.max_snapshots > 0) {
    parts.push(`${value.max_snapshots} snapshots`)
  }
  if (value.max_age !== undefined && value.max_age !== '') {
    parts.push(value.max_age)
  }
  return parts.join(' · ')
}

function objectKind(key: string): string {
  if (key.endsWith('.manifest.json')) {
    return 'manifest'
  }
  if (key.endsWith('.snapshot.json.gz')) {
    return 'snapshot'
  }
  if (key.endsWith('/latest.json')) {
    return 'latest'
  }
  if (key.endsWith('.json')) {
    return 'envelope'
  }
  return 'object'
}

export default function Backups() {
  const status = useApi(() => api.backupStatus(), [])
  const enabled = status.data?.enabled === true
  const history = useApi(enabled ? () => api.backupList() : null, [enabled])
  const anchorage = useApi(() => api.anchorageStatus(), [])
  const anchorageBackup = anchorage.data?.backup
  const anchorageBackupEnabled = anchorage.data?.enabled === true && anchorageBackup?.enabled === true
  const anchorageObjects = useApi(
    anchorageBackupEnabled ? () => api.anchorageBackupList() : null,
    [anchorageBackupEnabled],
  )
  const escrow = useApi(() => api.keyEscrowStatus(), [])
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [escrowBusy, setEscrowBusy] = useState(false)
  const [escrowMessage, setEscrowMessage] = useState<string | null>(null)
  const [escrowActionError, setEscrowActionError] = useState<string | null>(null)

  const running = status.data?.running === true
  const last = status.data?.last
  const retention = status.data?.retention
  const escrowRunning = escrow.data?.running === true
  const escrowLast = escrow.data?.last

  useEffect(() => {
    if (!running) {
      return
    }
    const timer = window.setInterval(() => status.reload(), 2000)
    return () => window.clearInterval(timer)
  }, [running, status.reload])

  useEffect(() => {
    if (!escrowRunning) {
      return
    }
    const timer = window.setInterval(() => escrow.reload(), 2000)
    return () => window.clearInterval(timer)
  }, [escrowRunning, escrow.reload])

  async function run() {
    setBusy(true)
    setActionError(null)
    setMessage(null)
    try {
      await api.backupRun()
      setMessage('Backup started. The list refreshes when it finishes.')
      status.reload()
      window.setTimeout(() => history.reload(), 1500)
    } catch (reason) {
      setActionError(describeError(reason).message)
    } finally {
      setBusy(false)
    }
  }

  async function runEscrow() {
    setEscrowBusy(true)
    setEscrowActionError(null)
    setEscrowMessage(null)
    try {
      await api.keyEscrowRun()
      setEscrowMessage('Key escrow started.')
      escrow.reload()
    } catch (reason) {
      setEscrowActionError(describeError(reason).message)
    } finally {
      setEscrowBusy(false)
    }
  }

  const objects: BackupObject[] = history.data ?? []
  const envelopeObjects: BackupObject[] = anchorageObjects.data ?? []
  const anchorageLastAt = anchorageBackup?.last_at

  function refreshAll() {
    status.reload()
    history.reload()
    anchorage.reload()
    if (anchorageBackupEnabled) {
      anchorageObjects.reload()
    }
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Operations</p>
          <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Backups</h1>
          <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted">
            Encrypted logical snapshots of the store, uploaded to S3-compatible storage. The encryption key is not
            included.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" onClick={refreshAll} disabled={status.loading || anchorage.loading}>
            Refresh
          </Button>
          <Button variant="primary" onClick={run} disabled={!enabled || running || busy}>
            {running || busy ? 'Running…' : 'Run now'}
          </Button>
        </div>
      </div>

      {message !== null && (
        <p role="status" className="mt-4 rounded-control border border-accent/25 bg-accent-soft px-2.5 py-2 text-xs text-accent-deep">
          {message}
        </p>
      )}
      {actionError !== null && (
        <p role="alert" className="mt-4 rounded-control border border-danger/30 bg-danger-soft px-2.5 py-2 text-xs text-danger">
          {actionError}
        </p>
      )}

      {status.error !== null && <ErrorState error={status.error} onRetry={status.reload} />}

      {status.data === null && status.error === null && (
        <div className="mt-6 h-40 animate-pulse rounded-card border border-line bg-surface" aria-hidden="true" />
      )}

      {status.data !== null && (
        <Panel className="mt-6">
          <PanelHeader
            title="Backup status"
            description={enabled ? 'Destination and last run' : 'Configure backup.* to enable backups'}
            actions={<Badge tone={enabled ? 'accent' : 'neutral'}>{enabled ? 'enabled' : 'disabled'}</Badge>}
          />
          <div className="grid gap-x-6 gap-y-5 p-5 sm:grid-cols-2 xl:grid-cols-3">
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Destination</p>
              <p className="mt-1 truncate font-mono text-sm text-ink">
                {status.data.bucket ? `${status.data.bucket}/${status.data.prefix ?? ''}` : 'Not configured'}
              </p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Schedule</p>
              <p className="mt-1 font-mono text-sm text-ink">{status.data.schedule ?? '—'} (UTC)</p>
              <p className="mt-1 text-2xs text-muted">Next: {formatNext(status.data.next_run)}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Retention</p>
              <p className="mt-1 font-mono text-sm text-ink">{retentionLabel(retention)}</p>
              {retention?.enabled === true && retention.min_snapshots > 0 && (
                <p className="mt-1 text-2xs text-muted">Keep at least {retention.min_snapshots}</p>
              )}
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Last run</p>
              <div className="mt-1 flex flex-wrap items-center gap-2">
                <Badge tone={last === undefined ? 'neutral' : last.ok ? 'accent' : 'danger'}>
                  {last === undefined ? 'never' : last.ok ? 'succeeded' : 'failed'}
                </Badge>
                {last !== undefined && <span className="text-2xs text-muted">{relativeTime(last.finished_at)}</span>}
              </div>
              {last?.error !== undefined && <p className="mt-1 break-words text-2xs text-danger">{last.error}</p>}
              {last?.retention_error !== undefined && (
                <p className="mt-1 break-words text-2xs text-warn">{last.retention_error}</p>
              )}
              {(last?.pruned ?? 0) > 0 && <p className="mt-1 text-2xs text-muted">Pruned {last?.pruned} backups</p>}
            </div>
            {last?.ok === true && (
              <>
                <div>
                  <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Last size</p>
                  <p className="mt-1 font-mono text-sm text-ink">{formatBytes(last.size ?? 0)}</p>
                </div>
                <div className="xl:col-span-2">
                  <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">SHA-256</p>
                  <p className="mt-1 break-all font-mono text-2xs text-muted">{last.sha256 ?? '—'}</p>
                </div>
              </>
            )}
          </div>
          {running && (
            <p className="border-t border-line px-5 py-2.5 text-2xs text-accent-deep">A backup is running…</p>
          )}
        </Panel>
      )}

      <Panel className="mt-4">
        <PanelHeader
          title="Anchorage envelope backup"
          description="Encrypted keyset envelope in a separate bucket"
          actions={
            <div className="flex items-center gap-2">
              <Badge tone={anchorageBackupEnabled ? 'accent' : 'neutral'}>
                {anchorageBackupEnabled ? 'enabled' : anchorage.data?.enabled === true ? 'not configured' : 'disabled'}
              </Badge>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  anchorage.reload()
                  anchorageObjects.reload()
                }}
                disabled={anchorage.loading || anchorageObjects.loading}
              >
                Refresh
              </Button>
            </div>
          }
        />
        {anchorage.error !== null && (
          <div className="p-4">
            <ErrorState error={anchorage.error} onRetry={anchorage.reload} />
          </div>
        )}
        {anchorage.data === null && anchorage.error === null && (
          <p className="p-5 text-sm text-muted">Loading Anchorage status…</p>
        )}
        {anchorage.data !== null && anchorage.data.enabled !== true && (
          <div className="px-5 py-8 text-center">
            <CloudIcon className="mx-auto h-5 w-5 text-muted-2" />
            <p className="mt-2 text-sm font-medium text-ink">Anchorage is not configured</p>
            <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted">
              Enable Anchorage in the chart to back up the keyset envelope separately from data snapshots.
            </p>
          </div>
        )}
        {anchorage.data !== null && anchorage.data.enabled === true && (
          <>
            <div className="grid gap-x-6 gap-y-5 p-5 sm:grid-cols-2 xl:grid-cols-3">
              <div>
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">State</p>
                <p className="mt-1 font-mono text-sm text-ink">
                  {anchorage.data.state ?? '—'}
                  {anchorage.data.version !== undefined ? ` · v${anchorage.data.version}` : ''}
                </p>
              </div>
              <div>
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Last upload</p>
                <div className="mt-1 flex flex-wrap items-center gap-2">
                  <Badge tone={anchorageBackup?.enabled !== true ? 'neutral' : anchorageBackup.last_error ? 'danger' : anchorageLastAt ? 'accent' : 'neutral'}>
                    {anchorageBackup?.enabled !== true
                      ? 'not configured'
                      : anchorageBackup.last_error
                        ? 'failed'
                        : anchorageLastAt
                          ? 'succeeded'
                          : 'never'}
                  </Badge>
                  {anchorageLastAt !== undefined && <span className="text-2xs text-muted">{relativeTime(anchorageLastAt)}</span>}
                </div>
                {anchorageBackup?.last_error !== undefined && anchorageBackup.last_error !== '' && (
                  <p className="mt-1 break-words text-2xs text-danger">{anchorageBackup.last_error}</p>
                )}
              </div>
              <div>
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Envelope objects</p>
                <p className="mt-1 font-mono text-sm text-ink">
                  {anchorageBackup?.enabled !== true
                    ? '—'
                    : anchorageObjects.data === null
                      ? anchorageObjects.loading
                        ? 'loading…'
                        : '—'
                      : plural(envelopeObjects.length, 'object', 'objects')}
                </p>
              </div>
            </div>
            {anchorageBackup?.enabled !== true && (
              <p className="border-t border-line px-5 py-3 text-xs text-muted">
                Configure <span className="font-mono">anchorage.backup</span> in the chart to upload the envelope to{' '}
                <span className="font-mono">ans-anchorage</span>.
              </p>
            )}
            {anchorageBackup?.enabled === true && anchorageObjects.error !== null && (
              <div className="border-t border-line p-4">
                <ErrorState error={anchorageObjects.error} onRetry={anchorageObjects.reload} />
              </div>
            )}
            {anchorageBackup?.enabled === true && anchorageObjects.data === null && anchorageObjects.error === null && (
              <div className="space-y-2 border-t border-line p-4" aria-hidden="true">
                {[0, 1, 2].map((index) => (
                  <div key={index} className="h-8 animate-pulse rounded bg-surface-muted" />
                ))}
              </div>
            )}
            {anchorageBackup?.enabled === true && anchorageObjects.data !== null && envelopeObjects.length === 0 && (
              <div className="border-t border-line px-5 py-8 text-center">
                <CloudIcon className="mx-auto h-5 w-5 text-muted-2" />
                <p className="mt-2 text-sm font-medium text-ink">No envelope backups yet</p>
                <p className="mt-1 text-xs text-muted">Anchorage uploads the envelope on startup, init and keyset rotation.</p>
              </div>
            )}
            {anchorageBackup?.enabled === true && envelopeObjects.length > 0 && (
              <div className="overflow-x-auto border-t border-line">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-line bg-surface-muted text-2xs uppercase tracking-[0.08em] text-muted">
                    <tr>
                      <th className="px-4 py-2 font-semibold">Object</th>
                      <th className="px-4 py-2 font-semibold">Type</th>
                      <th className="px-4 py-2 font-semibold">Size</th>
                      <th className="px-4 py-2 font-semibold">Updated</th>
                    </tr>
                  </thead>
                  <tbody>
                    {envelopeObjects.map((object) => (
                      <tr key={object.key} className="border-b border-line/70 last:border-b-0">
                        <td className="max-w-[280px] px-4 py-2.5">
                          <span className="block truncate font-mono text-2xs text-ink" title={object.key}>
                            {object.key}
                          </span>
                        </td>
                        <td className="px-4 py-2.5">
                          <Badge tone={objectKind(object.key) === 'latest' ? 'accent' : 'neutral'}>{objectKind(object.key)}</Badge>
                        </td>
                        <td className="px-4 py-2.5 text-muted">{formatBytes(object.size)}</td>
                        <td className="px-4 py-2.5 text-muted">{relativeTime(object.last_modified)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </>
        )}
        <p className="flex gap-2 border-t border-line px-5 py-3 text-2xs leading-relaxed text-muted">
          <KeyIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          The envelope is encrypted by the offline passphrase; restore it from <span className="font-mono">latest.json</span>{' '}
          or a timestamped copy. Objects stay until bucket cleanup or lifecycle rules remove them.
        </p>
      </Panel>

      <Panel className="mt-4">
        <PanelHeader
          title="Key escrow"
          description="Age-encrypted keyset in a separate bucket"
          actions={
            <div className="flex items-center gap-2">
              <Badge tone={escrow.data?.enabled === true ? 'accent' : 'neutral'}>
                {escrow.data?.enabled === true ? 'enabled' : 'not configured'}
              </Badge>
              <Button
                size="sm"
                variant="primary"
                onClick={runEscrow}
                disabled={escrow.data?.enabled !== true || escrowRunning || escrowBusy}
              >
                {escrowRunning || escrowBusy ? 'Escrowing…' : 'Escrow now'}
              </Button>
            </div>
          }
        />
        {escrow.error !== null && (
          <div className="p-4">
            <ErrorState error={escrow.error} onRetry={escrow.reload} />
          </div>
        )}
        {escrow.data === null && escrow.error === null && (
          <p className="p-5 text-sm text-muted">Loading key escrow…</p>
        )}
        {escrow.data !== null && (
          <div className="grid gap-x-6 gap-y-5 p-5 sm:grid-cols-2 xl:grid-cols-3">
            <div className="min-w-0">
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Age recipient</p>
              <p className="mt-1 truncate font-mono text-xs text-ink" title={escrow.data.recipient}>
                {escrow.data.recipient ?? 'not configured'}
              </p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Escrow prefix</p>
              <p className="mt-1 truncate font-mono text-sm text-ink">{escrow.data.prefix ?? '—'}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Last escrow</p>
              <div className="mt-1 flex flex-wrap items-center gap-2">
                <Badge
                  tone={
                    escrowLast === undefined
                      ? 'neutral'
                      : escrowLast.ok
                        ? 'accent'
                        : 'danger'
                  }
                >
                  {escrowLast === undefined
                    ? 'never'
                    : escrowLast.skipped
                      ? 'current'
                      : escrowLast.ok
                        ? 'succeeded'
                        : 'failed'}
                </Badge>
                {escrowLast !== undefined && <span className="text-2xs text-muted">{relativeTime(escrowLast.finished_at)}</span>}
              </div>
              {escrowLast?.error !== undefined && <p className="mt-1 break-words text-2xs text-danger">{escrowLast.error}</p>}
            </div>
            {escrowLast?.key_sha256 !== undefined && (
              <div className="min-w-0 sm:col-span-2 xl:col-span-3">
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Keyset fingerprint</p>
                <p className="mt-1 break-all font-mono text-2xs text-muted" title={escrowLast.key_sha256}>
                  {escrowLast.key_sha256}
                </p>
              </div>
            )}
            {escrow.data.enabled !== true && (
              <p className="text-xs text-muted sm:col-span-2 xl:col-span-3">
                Configure <span className="font-mono">key_escrow.*</span> and restart to enable age-encrypted escrow.
              </p>
            )}
          </div>
        )}
        {escrowMessage !== null && (
          <p role="status" className="border-t border-line px-5 py-2.5 text-xs text-accent-deep">
            {escrowMessage}
          </p>
        )}
        {escrowActionError !== null && (
          <p role="alert" className="border-t border-line px-5 py-2.5 text-xs text-danger">
            {escrowActionError}
          </p>
        )}
        <p className="flex gap-2 border-t border-line px-5 py-3 text-2xs leading-relaxed text-muted">
          <KeyIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          The age private identity is never stored here. Keep it in a separate secret manager or offline escrow; it is
          required only for restore.
        </p>
      </Panel>

      <div className="mt-4 flex gap-2.5 rounded-card border border-warn/30 bg-warn-soft p-4 text-xs leading-relaxed text-warn">
        <LockIcon className="mt-0.5 h-4 w-4 shrink-0" />
        <p>
          <span className="font-semibold">Keep the master key out of this bucket.</span> The key is required to restore
          these objects; store it in a separate KMS, secret manager or offline escrow. When retention is configured,
          ans deletes only complete snapshot/manifest pairs for this cluster after a successful backup; otherwise
          objects stay until a bucket lifecycle policy or manual cleanup removes them.
        </p>
      </div>

      <Panel className="mt-4">
        <PanelHeader
          title="Recent objects"
          description={enabled ? plural(objects.length, 'object', 'objects') : 'Backups are disabled'}
          actions={
            <Button size="sm" variant="ghost" onClick={history.reload} disabled={!enabled || history.loading}>
              Refresh
            </Button>
          }
        />
        {!enabled && (
          <div className="px-5 py-8 text-center">
            <CloudIcon className="mx-auto h-5 w-5 text-muted-2" />
            <p className="mt-2 text-sm font-medium text-ink">Backups are disabled</p>
            <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted">
              Configure the S3 endpoint, bucket, credentials and schedule in the backend configuration, then restart.
            </p>
          </div>
        )}
        {enabled && history.error !== null && <ErrorState error={history.error} onRetry={history.reload} />}
        {enabled && history.data === null && history.error === null && (
          <div className="space-y-2 p-4" aria-hidden="true">
            {[0, 1, 2].map((index) => (
              <div key={index} className="h-8 animate-pulse rounded bg-surface-muted" />
            ))}
          </div>
        )}
        {enabled && history.data !== null && objects.length === 0 && (
          <div className="px-5 py-8 text-center">
            <CloudIcon className="mx-auto h-5 w-5 text-muted-2" />
            <p className="mt-2 text-sm font-medium text-ink">No backups yet</p>
            <p className="mt-1 text-xs text-muted">Press Run now to create the first snapshot.</p>
          </div>
        )}
        {enabled && objects.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-line bg-surface-muted text-2xs uppercase tracking-[0.08em] text-muted">
                <tr>
                  <th className="px-4 py-2 font-semibold">Object</th>
                  <th className="px-4 py-2 font-semibold">Type</th>
                  <th className="px-4 py-2 font-semibold">Size</th>
                  <th className="px-4 py-2 font-semibold">Updated</th>
                </tr>
              </thead>
              <tbody>
                {objects.map((object) => (
                  <tr key={object.key} className="border-b border-line/70 last:border-b-0">
                    <td className="max-w-[280px] px-4 py-2.5">
                      <span className="block truncate font-mono text-2xs text-ink" title={object.key}>
                        {object.key}
                      </span>
                    </td>
                    <td className="px-4 py-2.5">
                      <Badge tone={objectKind(object.key) === 'snapshot' ? 'accent' : 'neutral'}>{objectKind(object.key)}</Badge>
                    </td>
                    <td className="px-4 py-2.5 text-muted">{formatBytes(object.size)}</td>
                    <td className="px-4 py-2.5 text-muted">{relativeTime(object.last_modified)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </section>
  )
}

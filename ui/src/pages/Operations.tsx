import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import { api, type ClusterHealth, type ClusterStatus, type KeyStatus, type Readiness } from '../api'
import { ErrorState } from '../components/States'
import { CloudIcon, KeyIcon, ShieldIcon } from '../components/icons'
import { Badge, Button, Panel, PanelHeader } from '../components/ui'
import { plural, relativeTime } from '../format'
import { useApi } from '../hooks/useApi'

function valueOrDash(value: string | undefined | null): string {
  return value === undefined || value === null || value === '' ? '—' : value
}

function clusterState(cluster: ClusterStatus | null): 'assembled' | 'degraded' | 'unknown' {
  if (cluster === null) {
    return 'unknown'
  }
  return cluster.leader !== null && cluster.members.some((member) => member.voter) ? 'assembled' : 'degraded'
}

function readinessTone(readiness: Readiness | null): 'accent' | 'danger' | 'neutral' {
  if (readiness === null) {
    return 'neutral'
  }
  return readiness.status === 'ready' ? 'accent' : 'danger'
}

function quorumTone(health: ClusterHealth | null): 'accent' | 'danger' | 'neutral' {
  if (health === null) {
    return 'neutral'
  }
  return health.quorum ? 'accent' : 'danger'
}

export default function Operations() {
  const cluster = useApi(() => api.clusterStatus(), [])
  const health = useApi(() => api.clusterHealth(), [])
  const keys = useApi(() => api.keyStatus(), [])
  const readiness = useApi(() => api.readiness(), [])
  const backup = useApi(() => api.backupStatus(), [])
  const escrow = useApi(() => api.keyEscrowStatus(), [])

  const firstError = cluster.error ?? keys.error ?? readiness.error ?? backup.error ?? escrow.error
  const loading =
    cluster.loading || keys.loading || readiness.loading || backup.loading || escrow.loading
  const state = clusterState(cluster.data)
  const voters = cluster.data?.members.filter((member) => member.voter).length ?? 0
  const keyStatus: KeyStatus | null = keys.data
  const ready: Readiness | null = readiness.data
  const backupLast = backup.data?.last
  const escrowLast = escrow.data?.last

  useEffect(() => {
    const timer = window.setInterval(() => health.reload(), 10000)
    return () => window.clearInterval(timer)
  }, [health.reload])

  function refreshAll() {
    cluster.reload()
    health.reload()
    keys.reload()
    readiness.reload()
    backup.reload()
    escrow.reload()
  }

  return (
    <section>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-2xs font-semibold uppercase tracking-[0.12em] text-muted">Operations</p>
          <h1 className="mt-1 text-2xl font-semibold tracking-tight text-ink sm:text-3xl">Crow&apos;s Nest</h1>
          <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted">
            Read-only view of cluster assembly, node health, keys, readiness and backup state. No mutations from this
            page.
          </p>
          <div className="mt-3 flex flex-wrap gap-1.5">
            <Badge tone={state === 'assembled' ? 'accent' : state === 'degraded' ? 'danger' : 'neutral'}>
              {state === 'assembled' ? 'cluster assembled' : state === 'degraded' ? 'cluster degraded' : 'checking cluster'}
            </Badge>
            <Badge tone={readinessTone(ready)}>{ready?.status === 'ready' ? 'ready' : ready === null ? 'checking readiness' : 'not ready'}</Badge>
            {keyStatus?.maintenance === true && <Badge tone="warn">maintenance</Badge>}
          </div>
        </div>
        <Button size="sm" onClick={refreshAll} disabled={loading}>
          Refresh
        </Button>
      </div>

      {firstError !== null && <ErrorState error={firstError} onRetry={refreshAll} />}

      {cluster.data === null && cluster.error === null && (
        <div className="mt-6 h-48 animate-pulse rounded-card border border-line bg-surface" aria-hidden="true" />
      )}

      {cluster.data !== null && (
        <Panel className="mt-6">
          <PanelHeader
            title="Raft cluster"
            description={state === 'assembled' ? 'Leader and voter membership' : 'Leader is not currently known'}
            actions={<Badge tone={state === 'assembled' ? 'accent' : 'danger'}>{state}</Badge>}
          />
          <div className="grid gap-x-6 gap-y-5 p-5 sm:grid-cols-2 xl:grid-cols-3">
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Leader</p>
              <p className="mt-1 font-mono text-sm text-ink">{valueOrDash(cluster.data.leader)}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Voters</p>
              <p className="mt-1 font-mono text-sm text-ink">
                {voters}/{cluster.data.members.length}
              </p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Applied index</p>
              <p className="mt-1 font-mono text-sm text-ink">{cluster.data.applied_index}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Term</p>
              <p className="mt-1 font-mono text-sm text-ink">{cluster.data.term}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Cluster ID</p>
              <p className="mt-1 truncate font-mono text-xs text-ink">{cluster.data.cluster_id}</p>
            </div>
            <div>
              <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Store ID</p>
              <p className="mt-1 truncate font-mono text-xs text-ink">{cluster.data.store_id}</p>
            </div>
          </div>
          <div className="border-t border-line">
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-line text-2xs uppercase tracking-[0.1em] text-muted">
                  <th className="px-5 py-2.5 font-semibold">Node</th>
                  <th className="px-5 py-2.5 font-semibold">Raft address</th>
                  <th className="px-5 py-2.5 font-semibold">Role</th>
                </tr>
              </thead>
              <tbody>
                {cluster.data.members.map((member) => (
                  <tr key={member.id} className="border-b border-line/70 last:border-b-0">
                    <td className="px-5 py-2.5 font-mono text-ink">{member.id}</td>
                    <td className="px-5 py-2.5 font-mono text-muted">{member.address}</td>
                    <td className="px-5 py-2.5">
                      {member.leader ? (
                        <Badge tone="accent">leader</Badge>
                      ) : member.voter ? (
                        <Badge tone="neutral">voter</Badge>
                      ) : (
                        <Badge tone="neutral">non-voter</Badge>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Panel>
      )}

      {health.data === null && health.loading && (
        <div className="mt-4 h-40 animate-pulse rounded-card border border-line bg-surface" aria-hidden="true" />
      )}

      {health.data === null && health.error !== null && (
        <div className="mt-4">
          <ErrorState error={health.error} onRetry={() => health.reload()} />
        </div>
      )}

      {health.data !== null && (
        <Panel className="mt-4">
          <PanelHeader
            title="Node health"
            description="Probed through each node's API by the leader"
            actions={
              <div className="flex flex-wrap gap-1.5">
                <Badge tone={quorumTone(health.data)}>{health.data.quorum ? 'quorum' : 'no quorum'}</Badge>
                <Badge tone={health.data.reachable < health.data.voters ? 'warn' : 'neutral'}>
                  {health.data.reachable}/{health.data.voters} reachable
                </Badge>
              </div>
            }
          />
          <div className="overflow-x-auto border-t border-line">
            <table className="w-full min-w-[720px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-line text-2xs uppercase tracking-[0.1em] text-muted">
                  <th className="px-5 py-2.5 font-semibold">Node</th>
                  <th className="px-5 py-2.5 font-semibold">State</th>
                  <th className="px-5 py-2.5 font-semibold">Reachable</th>
                  <th className="px-5 py-2.5 font-semibold">Ready</th>
                  <th className="px-5 py-2.5 font-semibold">Applied</th>
                  <th className="px-5 py-2.5 font-semibold">Lag</th>
                  <th className="px-5 py-2.5 font-semibold">Last contact</th>
                </tr>
              </thead>
              <tbody>
                {health.data.members.map((member) => (
                  <tr key={member.id} className="border-b border-line/70 align-top last:border-b-0">
                    <td className="px-5 py-3">
                      <p className="font-mono text-ink">{member.id}</p>
                      {member.api_url !== undefined && (
                        <p className="mt-0.5 break-all font-mono text-2xs text-muted">{member.api_url}</p>
                      )}
                      {member.error !== undefined && <p className="mt-1 text-2xs text-danger">{member.error}</p>}
                    </td>
                    <td className="px-5 py-3 text-muted">{valueOrDash(member.state)}</td>
                    <td className="px-5 py-3">
                      <Badge tone={member.reachable ? 'accent' : 'danger'}>
                        {member.reachable ? 'reachable' : 'unreachable'}
                      </Badge>
                    </td>
                    <td className="px-5 py-3">
                      <Badge tone={member.ready ? 'accent' : 'danger'}>{member.ready ? 'ready' : 'not ready'}</Badge>
                      {member.ready_reason !== undefined && (
                        <p className="mt-1 text-2xs text-warn">{member.ready_reason}</p>
                      )}
                    </td>
                    <td className="px-5 py-3 font-mono text-ink">{member.applied_index ?? '—'}</td>
                    <td className="px-5 py-3 font-mono text-ink">{member.lag ?? '—'}</td>
                    <td className="px-5 py-3 font-mono text-muted">{valueOrDash(member.last_contact)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="border-t border-line px-5 py-3 text-2xs leading-relaxed text-muted">
            Checked {relativeTime(health.data.checked_at)}; refreshes every 10 seconds. Quorum is the leader&apos;s own
            leadership check; lag is the leader applied index minus the member&apos;s.
          </p>
        </Panel>
      )}

      <div className="mt-4 grid items-start gap-4 xl:grid-cols-2">
        <Panel>
          <PanelHeader
            title="Keys"
            description="Current keyset and maintenance state"
            actions={<Badge tone={keyStatus?.maintenance === true ? 'warn' : 'neutral'}>{keyStatus?.maintenance === true ? 'maintenance' : 'active'}</Badge>}
          />
          {keyStatus === null ? (
            <div className="px-5 py-6 text-sm text-muted">{keys.error === null ? 'Loading…' : 'Unavailable'}</div>
          ) : (
            <div className="grid gap-x-6 gap-y-5 p-5 sm:grid-cols-2">
              <div>
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Primary key ID</p>
                <p className="mt-1 font-mono text-sm text-ink">{keyStatus.primary_key_id}</p>
              </div>
              <div>
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Key IDs</p>
                <p className="mt-1 break-all font-mono text-xs text-ink">{keyStatus.key_ids.join(', ')}</p>
              </div>
              <div className="sm:col-span-2">
                <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Last re-encrypt</p>
                <p className="mt-1 text-xs text-ink">
                  {keyStatus.rotation.running
                    ? 'running'
                    : keyStatus.rotation.finished_at !== undefined
                      ? `${keyStatus.rotation.error === undefined ? 'completed' : 'failed'} ${relativeTime(keyStatus.rotation.finished_at)}`
                      : 'not run'}
                </p>
                {keyStatus.rotation.error !== undefined && (
                  <p className="mt-1 break-words text-2xs text-danger">{keyStatus.rotation.error}</p>
                )}
              </div>
            </div>
          )}
        </Panel>

        <Panel>
          <PanelHeader
            title="Readiness"
            description="The process readiness endpoint"
            actions={<Badge tone={readinessTone(ready)}>{ready?.status ?? 'checking'}</Badge>}
          />
          <div className="p-5">
            <p className="text-2xs font-semibold uppercase tracking-[0.1em] text-muted">Status</p>
            <p className="mt-1 text-sm text-ink">{ready?.status ?? 'checking…'}</p>
            {ready?.reason !== undefined && (
              <p className="mt-2 rounded-control border border-warn/30 bg-warn-soft px-2.5 py-2 text-xs text-warn">
                {ready.reason}
              </p>
            )}
          </div>
        </Panel>
      </div>

      <div className="mt-4 grid items-start gap-4 xl:grid-cols-2">
        <Panel>
          <PanelHeader
            title="Backups"
            description="Encrypted snapshot destination"
            actions={<Badge tone={backup.data?.enabled === true ? 'accent' : 'neutral'}>{backup.data?.enabled === true ? 'enabled' : 'disabled'}</Badge>}
          />
          <div className="p-5">
            <p className="text-xs text-muted">
              {backup.data?.bucket ? `${backup.data.bucket}/${backup.data.prefix ?? ''}` : 'Not configured'}
            </p>
            {backupLast !== undefined && (
              <p className="mt-2 text-xs text-ink">
                Last run: {backupLast.ok ? 'succeeded' : 'failed'} {relativeTime(backupLast.finished_at)}
              </p>
            )}
            <Link to="/backups" className="mt-2 inline-block text-xs text-accent-deep underline underline-offset-2">
              Open backups
            </Link>
          </div>
        </Panel>

        <Panel>
          <PanelHeader
            title="Key escrow"
            description="Age-encrypted keyset copy"
            actions={<Badge tone={escrow.data?.enabled === true ? 'accent' : 'neutral'}>{escrow.data?.enabled === true ? 'enabled' : 'disabled'}</Badge>}
          />
          <div className="p-5">
            <p className="text-xs text-muted">
              {escrow.data?.enabled === true ? 'A separate key copy is configured.' : 'Key escrow is not configured.'}
            </p>
            {escrowLast !== undefined && (
              <p className="mt-2 text-xs text-ink">
                Last escrow: {escrowLast.ok ? 'succeeded' : 'failed'} {relativeTime(escrowLast.finished_at)}
              </p>
            )}
            <Link to="/backups" className="mt-2 inline-block text-xs text-accent-deep underline underline-offset-2">
              Open key escrow
            </Link>
          </div>
        </Panel>
      </div>

      <p className="mt-4 flex gap-2 text-2xs leading-relaxed text-muted">
        <ShieldIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
        This page is read-only. Membership changes, key rotation and backup runs stay in the CLI/API with their normal
        safeguards.
      </p>
      <p className="mt-2 flex gap-2 text-2xs leading-relaxed text-muted">
        <KeyIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
        {plural(voters, 'voter', 'voters')} reported by the cluster; node health is probed through each node&apos;s API.
      </p>
      <p className="mt-2 flex gap-2 text-2xs leading-relaxed text-muted">
        <CloudIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
        The page reads the existing status endpoints only; it never fetches secret values.
      </p>
    </section>
  )
}

export interface AuditFilters {
  op?: string
  decision?: string
  caller?: string
  project?: string
  env?: string
  secret?: string
  from?: string
  to?: string
}

export interface AuditDraft {
  op: string
  decision: string
  caller: string
  project: string
  env: string
  secret: string
  from: string
  to: string
}

export const emptyAuditDraft: AuditDraft = {
  op: '',
  decision: '',
  caller: '',
  project: '',
  env: '',
  secret: '',
  from: '',
  to: '',
}

/** Read audit filter fields from a URL query string for deep links. */
export function auditDraftFromQuery(search: string): AuditDraft {
  const params = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search)
  return {
    ...emptyAuditDraft,
    op: params.get('op')?.trim() ?? '',
    decision: params.get('decision')?.trim() ?? '',
    caller: params.get('caller')?.trim() ?? '',
    project: params.get('project')?.trim() ?? '',
    env: params.get('env')?.trim() ?? '',
    secret: params.get('secret')?.trim() ?? '',
  }
}

export function auditFiltersFromDraft(draft: AuditDraft): AuditFilters {
  return {
    op: draft.op,
    decision: draft.decision,
    caller: draft.caller,
    project: draft.project,
    env: draft.env,
    secret: draft.secret,
    from: rfc3339(draft.from),
    to: rfc3339(draft.to),
  }
}

/** Build the query string for GET /v1/audit. */
export function auditQuery(filters: AuditFilters, cursor?: string | null, limit = 100): string {
  const params = new URLSearchParams()
  params.set('limit', String(limit))
  for (const [key, value] of Object.entries(filters)) {
    const trimmed = value?.trim()
    if (trimmed) {
      params.set(key, trimmed)
    }
  }
  if (cursor) {
    params.set('cursor', cursor)
  }
  return params.toString()
}

/** Convert a datetime-local value to the RFC3339 the API expects. */
export function rfc3339(value: string): string | undefined {
  if (!value) {
    return undefined
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return undefined
  }
  return date.toISOString()
}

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

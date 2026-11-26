import { clearToken, getToken } from './auth'

export interface ApiErrorPayload {
  code?: string
  message?: string
  details?: Record<string, unknown>
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message?: string,
    readonly details?: Record<string, unknown>,
  ) {
    super(message || code)
    this.name = 'ApiError'
  }
}

let unauthorizedHandler: (() => void) | null = null

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler
}

export interface RequestOptions {
  method?: string
  body?: unknown
  token?: string
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const token = options.token ?? getToken()
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (token !== '') {
    headers.Authorization = `Bearer ${token}`
  }
  let body: string | undefined
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.body)
  }

  const response = await fetch(path, {
    method: options.method ?? (body === undefined ? 'GET' : 'POST'),
    headers,
    body,
  })

  if (response.status === 401) {
    if (options.token === undefined) {
      clearToken()
      unauthorizedHandler?.()
    }
    throw new ApiError(401, 'unauthenticated', 'a valid token is required')
  }
  if (!response.ok) {
    let payload: { error?: ApiErrorPayload } = {}
    try {
      payload = (await response.json()) as { error?: ApiErrorPayload }
    } catch {
      // keep the status text
    }
    throw new ApiError(
      response.status,
      payload.error?.code ?? 'internal',
      payload.error?.message ?? response.statusText,
      payload.error?.details,
    )
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export interface ErrorDescription {
  code: string
  message: string
  action: string
}

export function describeError(error: unknown): ErrorDescription {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 401:
        return { code: error.code, message: 'Your token is missing, invalid or revoked.', action: 'Sign in again.' }
      case 403:
        return { code: error.code, message: 'You do not have access to this resource.', action: 'Ask an administrator for a binding.' }
      case 404:
        return { code: error.code, message: 'The resource does not exist.', action: 'Refresh the list.' }
      case 413:
        return { code: error.code, message: 'The value or document is too large.', action: 'Use a smaller value.' }
      case 503:
        return { code: error.code, message: 'The cluster is temporarily unavailable.', action: 'Retry in a moment.' }
      default:
        return { code: error.code, message: error.message, action: 'Retry; if it persists, check the backend logs.' }
    }
  }
  return { code: 'network', message: 'The backend is unreachable.', action: 'Check the connection and retry.' }
}

export interface Me {
  name: string
  root: boolean
  admin: boolean
  bindings: Record<string, string>
}

export interface ProjectSummary {
  name: string
  revision: number
}

export interface Project {
  project: string
  revision: number
  fields: Record<string, string>
}

export interface Field {
  project: string
  field: string
  value: string
  revision: number
}

export interface Identity {
  id: string
  name: string
  admin: boolean
  bindings: Record<string, string>
  created_at: string
}

export interface CreatedIdentity extends Identity {
  token: string
}

export const api = {
  me: (token?: string) => request<Me>('/v1/me', { token }),

  projects: () => request<{ projects: ProjectSummary[] }>('/v1/projects').then((r) => r.projects ?? []),

  project: (name: string) => request<Project>(`/v1/projects/${encodeURIComponent(name)}`),

  field: (name: string, field: string) =>
    request<Field>(`/v1/projects/${encodeURIComponent(name)}/fields/${encodeURIComponent(field)}`),

  putField: (name: string, field: string, value: string) =>
    request<{ revision: number }>(`/v1/projects/${encodeURIComponent(name)}/fields/${encodeURIComponent(field)}`, {
      method: 'PUT',
      body: { value },
    }),

  deleteField: (name: string, field: string) =>
    request<void>(`/v1/projects/${encodeURIComponent(name)}/fields/${encodeURIComponent(field)}`, {
      method: 'DELETE',
    }),

  identities: () => request<{ identities: Identity[] }>('/v1/identities').then((r) => r.identities ?? []),

  createIdentity: (name: string, admin: boolean, bindings: Record<string, string>) =>
    request<CreatedIdentity>('/v1/identities', { method: 'POST', body: { name, admin, bindings } }),

  updateIdentity: (id: string, name: string, admin: boolean, bindings: Record<string, string>) =>
    request<Identity>(`/v1/identities/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: { name, admin, bindings },
    }),

  deleteIdentity: (id: string) =>
    request<void>(`/v1/identities/${encodeURIComponent(id)}`, { method: 'DELETE' }),
}

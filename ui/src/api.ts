import { clearToken, getToken } from './auth'
import { apiPath } from './base'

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

  const response = await fetch(apiPath(path), {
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
      case 409:
        if (error.code === 'env_not_empty') {
          return { code: error.code, message: 'The environment still has secrets.', action: 'Delete its secrets first.' }
        }
        if (error.code === 'secret_exists') {
          return { code: error.code, message: 'The target secret already exists.', action: 'Choose another name or enable overwrite.' }
        }
        {
          const suggested = typeof error.details?.suggested_slug === 'string' ? error.details.suggested_slug : ''
          if (suggested !== '') {
            return {
              code: error.code,
              message: `Slug ${typeof error.details?.slug === 'string' ? error.details.slug : ''} is already taken.`,
              action: `Use ${suggested} or choose another slug.`,
            }
          }
        }
        return { code: error.code, message: 'The secret changed since you loaded it.', action: 'Reload the secret and try again.' }
      case 413:
        return { code: error.code, message: 'The value or document is too large.', action: 'Use a smaller value.' }
      case 422:
        return { code: error.code, message: 'The store uses an unsupported schema.', action: 'Start with a fresh store.' }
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
  default_viewer?: boolean
  bindings: Record<string, string>
  auth_method?: string
  user_id?: string
  must_change_password?: boolean
}

export interface EntityMetadata {
  slug?: string
  display_name?: string
  description?: string
  owner?: string
  tags?: string[]
  created_at?: string
  created_by?: string
  updated_at?: string
  updated_by?: string
}

export interface ProjectEnvSummary extends EntityMetadata {
  name: string
  slug?: string
  display_name?: string
  secret_count: number
}

export interface ProjectSummary extends EntityMetadata {
  name: string
  slug?: string
  display_name?: string
  revision: number
  env_count: number
  secret_count: number
  envs: ProjectEnvSummary[]
}

export interface SecretSummary extends EntityMetadata {
  revision: number
  updated_at: string
  fields: string[]
  slug?: string
  display_name?: string
}

export interface Env extends EntityMetadata {
  description?: string
  created_at: string
  secrets: Record<string, SecretSummary>
  slug?: string
  display_name?: string
}

export interface Project extends EntityMetadata {
  project: string
  slug?: string
  display_name?: string
  revision: number
  envs: Record<string, Env>
}

export interface Secret extends EntityMetadata {
  project: string
  env: string
  secret: string
  slug?: string
  display_name?: string
  revision: number
  project_revision: number
  fields: Record<string, string>
}

export interface EntityCreateInput {
  slug?: string
  displayName?: string
  description?: string
  owner?: string
  tags?: string[]
}

export interface SecretCreateInput extends EntityCreateInput {
  fields?: Record<string, string>
}

export interface MetadataPatch {
  display_name?: string
  description?: string
  owner?: string
  tags?: string[]
}

export interface MetadataView {
  project?: string
  env?: string
  secret?: string
  slug: string
  display_name: string
  description?: string
  owner?: string
  tags?: string[]
  created_at?: string
  created_by?: string
  updated_at?: string
  updated_by?: string
}

export interface SecretField {
  project: string
  env: string
  secret: string
  field: string
  value: string
  revision: number
  project_revision: number
}

export interface SecretRef {
  project: string
  env: string
  secret: string
  field: string
}

export interface CheckResult {
  ok: boolean
}

export interface SecretUsage {
  kind: string
  namespace?: string
  name: string
  project?: string
  source_repo?: string
  source_path?: string
  source_revision?: string
  owner?: string
  registered_by?: string
  updated_at?: string
  refs: string[]
}

export interface CopySecretResult {
  project: string
  env: string
  secret: string
  revision: number
  project_revision: number
}

export interface Identity {
  id: string
  name: string
  kind?: 'token' | 'user'
  admin: boolean
  default_viewer?: boolean
  bindings: Record<string, string>
  created_at: string
  expires_at: string | null
  expired: boolean
}

export interface AuthMethods {
  methods: string[]
}

export interface User {
  id: string
  username: string
  identity_id: string
  disabled: boolean
  must_change_password: boolean
  locked: boolean
  locked_until?: string | null
  last_login_at?: string | null
  source: string
  created_at: string
  updated_at: string
}

export interface LoginResult {
  token: string
  expires_at: string
  must_change_password: boolean
  user: User
  identity: Identity
}

export interface CreatedUser {
  user: User
  identity: Identity
  temporary_password: string
  must_change_password: boolean
}

export interface CreatedIdentity extends Identity {
  token: string
}

export interface BackupRunStatus {
  started_at: string
  finished_at: string
  ok: boolean
  error?: string
  object_key?: string
  manifest_key?: string
  size?: number
  sha256?: string
  pruned?: number
  retention_error?: string
}

export interface BackupRetention {
  max_snapshots: number
  max_age?: string
  min_snapshots: number
  enabled: boolean
}


export interface ClusterMember {
  id: string
  address: string
  voter: boolean
  leader: boolean
}

export interface ClusterStatus {
  cluster_id: string
  store_id: string
  leader: string | null
  term: number
  applied_index: number
  members: ClusterMember[]
}

export interface ClusterNodeHealth {
  id: string
  state: string
  leader: string
  term: number
  last_log_index: number
  applied_index: number
  last_contact?: string
}

export interface ClusterHealthMember extends Partial<ClusterNodeHealth> {
  id: string
  api_url?: string
  reachable: boolean
  ready: boolean
  ready_reason?: string
  lag?: number
  error?: string
}

export interface ClusterHealth {
  checked_at: string
  cluster_id: string
  leader: string | null
  quorum: boolean
  voters: number
  reachable: number
  ready: number
  leader_applied_index: number
  members: ClusterHealthMember[]
}

export interface KeyRotationStatus {
  running: boolean
  started_at?: string
  finished_at?: string
  error?: string
  projects?: number
  reencrypted?: number
}

export interface KeyStatus {
  primary_key_id: number
  key_ids: number[]
  maintenance: boolean
  rotation: KeyRotationStatus
}

export interface Readiness {
  status: 'ready' | 'not_ready'
  reason?: string
  http: number
}

export interface BackupStatus {
  enabled: boolean
  bucket?: string
  prefix?: string
  schedule?: string
  running: boolean
  last?: BackupRunStatus
  next_run?: string
  retention?: BackupRetention
}

export interface BackupObject {
  key: string
  size: number
  last_modified: string
}

export interface AnchorageBackupStatus {
  enabled: boolean
  last_at?: string
  last_error?: string
}

export interface AnchorageStatus {
  enabled: boolean
  state?: string
  initialized?: boolean
  version?: number
  backup?: AnchorageBackupStatus
}

export interface KeyEscrowRunStatus {
  started_at: string
  finished_at: string
  ok: boolean
  skipped?: boolean
  error?: string
  store_id?: string
  object_key?: string
  size?: number
  sha256?: string
  key_sha256?: string
}

export interface KeyEscrowStatus {
  enabled: boolean
  recipient?: string
  prefix?: string
  running: boolean
  last?: KeyEscrowRunStatus
}

export interface AuditEvent {
  id: number
  ts: string
  request_id?: string
  op: string
  caller?: string
  caller_id?: string
  project?: string
  env?: string
  secret?: string
  source_project?: string
  source_env?: string
  source_secret?: string
  secrets?: string[]
  field?: string
  fields?: string[]
  decision: string
  revision?: number
  ciphertext_sha256?: string
  duration_ms: number
}

export interface AuditPage {
  events: AuditEvent[]
  next_cursor: string | null
  retention: {
    max_events: number
    max_age: string
  }
}

export const api = {
  me: (token?: string) => request<Me>('/v1/me', { token }),

  clusterStatus: () => request<ClusterStatus>('/v1/cluster'),

  clusterHealth: () => request<ClusterHealth>('/v1/cluster/health'),

  keyStatus: () => request<KeyStatus>('/v1/keys/status'),

  readiness: async (): Promise<Readiness> => {
    // The backend also serves readiness under the base path, so the UI works
    // when only /<base>/ is exposed by a reverse proxy.
    const response = await fetch(apiPath('/readyz'))
    let payload: { status?: string; reason?: string } = {}
    try {
      payload = (await response.json()) as { status?: string; reason?: string }
    } catch {
      // readiness failures may not carry JSON
    }
    return {
      status: payload.status === 'ready' ? 'ready' : 'not_ready',
      reason: payload.reason,
      http: response.status,
    }
  },

  projects: () => request<{ projects: ProjectSummary[] }>('/v1/projects').then((r) => r.projects ?? []),

  project: (project: string) => request<Project>(`/v1/projects/${encodeURIComponent(project)}`),

  createProject: (input: string | EntityCreateInput) =>
    request<{ name: string; slug: string; display_name: string; revision: number }>('/v1/projects', {
      method: 'POST',
      body:
        typeof input === 'string'
          ? { name: input }
          : {
              slug: input.slug,
              display_name: input.displayName,
              description: input.description,
              owner: input.owner,
              tags: input.tags,
            },
    }),

  createEnv: (project: string, input: string | EntityCreateInput, description = '') =>
    request<{ project: string; env: string; slug: string; display_name: string; revision: number }>(
      `/v1/projects/${encodeURIComponent(project)}/envs`,
      {
        method: 'POST',
        body:
          typeof input === 'string'
            ? description === ''
              ? { name: input }
              : { name: input, description }
            : {
                slug: input.slug,
                display_name: input.displayName,
                description: input.description ?? description,
                owner: input.owner,
                tags: input.tags,
              },
      },
    ),

  deleteEnv: (project: string, env: string) =>
    request<void>(`/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}`, {
      method: 'DELETE',
    }),

  createSecret: (project: string, env: string, input: string | SecretCreateInput, fields: Record<string, string> = {}) => {
    const body =
      typeof input === 'string'
        ? Object.keys(fields).length === 0
          ? { name: input }
          : { name: input, fields }
        : {
            slug: input.slug,
            display_name: input.displayName,
            description: input.description,
            owner: input.owner,
            tags: input.tags,
            fields: input.fields ?? fields,
          }
    return request<{ project: string; env: string; secret: string; slug: string; display_name: string; revision: number; project_revision: number }>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets`,
      { method: 'POST', body },
    )
  },

  updateProjectMetadata: (project: string, patch: MetadataPatch) =>
    request<MetadataView>(`/v1/projects/${encodeURIComponent(project)}`, { method: 'PATCH', body: patch }),

  updateEnvMetadata: (project: string, env: string, patch: MetadataPatch) =>
    request<MetadataView>(`/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}`, {
      method: 'PATCH',
      body: patch,
    }),

  updateSecretMetadata: (project: string, env: string, secret: string, patch: MetadataPatch) =>
    request<MetadataView>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}`,
      { method: 'PATCH', body: patch },
    ),

  secret: (project: string, env: string, secret: string) =>
    request<Secret>(`/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}`),

  field: (project: string, env: string, secret: string, field: string) =>
    request<SecretField>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}/fields/${encodeURIComponent(field)}`,
    ),

  secretRefs: (project: string, env: string, secret: string) =>
    request<{ usages?: SecretUsage[] }>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}/refs`,
    ).then((response) => response.usages ?? []),

  check: (refs: SecretRef[]) => request<CheckResult>('/v1/check', { method: 'POST', body: { refs } }),

  copySecret: (project: string, env: string, secret: string, targetEnv: string, targetSecret: string, overwrite: boolean) =>
    request<CopySecretResult>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}/copy`,
      { method: 'POST', body: { target_env: targetEnv, target_secret: targetSecret, overwrite } },
    ),

  putSecret: (project: string, env: string, secret: string, ifRevision: number, fields: Record<string, string>) =>
    request<{ project_revision: number; secret_revision: number }>(
      `/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}`,
      { method: 'PUT', body: { if_revision: ifRevision, fields } },
    ),

  deleteSecret: (project: string, env: string, secret: string) =>
    request<void>(`/v1/projects/${encodeURIComponent(project)}/envs/${encodeURIComponent(env)}/secrets/${encodeURIComponent(secret)}`, {
      method: 'DELETE',
    }),

  authMethods: () => request<AuthMethods>('/v1/auth/methods', { token: '' }),

  login: (username: string, password: string) =>
    request<LoginResult>('/v1/auth/login', {
      method: 'POST',
      body: { username, password },
      token: '',
    }),

  logout: () => request<void>('/v1/auth/logout', { method: 'POST', body: {} }),

  changePassword: (currentPassword: string, newPassword: string) =>
    request<LoginResult>('/v1/auth/password', {
      method: 'POST',
      body: { current_password: currentPassword, new_password: newPassword },
    }),

  users: () => request<{ users: User[] }>('/v1/users').then((r) => r.users ?? []),

  createUser: (username: string, options: { identityId?: string; identity?: { name: string; admin: boolean; default_viewer: boolean } }) =>
    request<CreatedUser>('/v1/users', {
      method: 'POST',
      body: {
        username,
        ...(options.identityId === undefined ? {} : { identity_id: options.identityId }),
        ...(options.identity === undefined ? {} : { identity: options.identity }),
      },
    }),

  updateUser: (id: string, patch: { username?: string; identity_id?: string; disabled?: boolean; must_change_password?: boolean }) =>
    request<User>(`/v1/users/${encodeURIComponent(id)}`, { method: 'PUT', body: patch }),

  resetUserPassword: (id: string) =>
    request<{ user: User; temporary_password: string; must_change_password: boolean }>(
      `/v1/users/${encodeURIComponent(id)}/password`,
      { method: 'POST', body: {} },
    ),

  revokeUserSessions: (id: string) =>
    request<void>(`/v1/users/${encodeURIComponent(id)}/revoke`, { method: 'POST', body: {} }),

  identities: () => request<{ identities: Identity[] }>('/v1/identities').then((r) => r.identities ?? []),

  createIdentity: (name: string, admin: boolean, defaultViewer: boolean, bindings: Record<string, string>, expiresIn?: number) =>
    request<CreatedIdentity>('/v1/identities', {
      method: 'POST',
      body: { name, admin, default_viewer: defaultViewer, bindings, ...(expiresIn === undefined ? {} : { expires_in: expiresIn }) },
    }),

  updateIdentity: (id: string, name: string, admin: boolean, defaultViewer: boolean, bindings: Record<string, string>, expiresIn?: number) =>
    request<Identity>(`/v1/identities/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: { name, admin, default_viewer: defaultViewer, bindings, ...(expiresIn === undefined ? {} : { expires_in: expiresIn }) },
    }),

  rotateIdentity: (id: string, expiresIn?: number) =>
    request<CreatedIdentity>(`/v1/identities/${encodeURIComponent(id)}/rotate`, {
      method: 'POST',
      body: expiresIn === undefined ? {} : { expires_in: expiresIn },
    }),

  deleteIdentity: (id: string) =>
    request<void>(`/v1/identities/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  backupStatus: () => request<BackupStatus>('/v1/backups/status'),

  backupList: () => request<{ objects: BackupObject[] }>('/v1/backups').then((r) => r.objects ?? []),

  backupRun: () => request<{ started: boolean }>('/v1/backups/run', { method: 'POST' }),

  anchorageStatus: () => request<AnchorageStatus>('/v1/anchorage/status'),

  anchorageBackupList: () =>
    request<{ objects: BackupObject[] }>('/v1/anchorage/backups').then((r) => r.objects ?? []),

  keyEscrowStatus: () => request<KeyEscrowStatus>('/v1/key-escrow/status'),

  keyEscrowRun: () => request<{ started: boolean }>('/v1/key-escrow/run', { method: 'POST' }),

  audit: (query: string) => request<AuditPage>(`/v1/audit${query ? `?${query}` : ''}`),
}

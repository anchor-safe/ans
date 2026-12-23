import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, describeError, request, setUnauthorizedHandler } from './api'
import { clearToken, setToken } from './auth'

function respond(status: number, body?: unknown): void {
  const payload = body === undefined ? null : JSON.stringify(body)
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(
      new Response(payload, {
        status,
        headers: payload === null ? {} : { 'Content-Type': 'application/json' },
      }),
    ),
  )
}

describe('api client', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    setUnauthorizedHandler(null)
  })

  it('reads readiness under the base path', async () => {
    const existing = document.querySelector('base')
    existing?.remove()
    const base = document.createElement('base')
    base.href = '/ans/'
    document.head.appendChild(base)
    try {
      respond(200, { status: 'ready' })
      await expect(api.readiness()).resolves.toMatchObject({ status: 'ready', http: 200 })
      expect(vi.mocked(fetch).mock.calls[0][0]).toBe('/ans/readyz')
    } finally {
      base.remove()
    }
  })

  it('sends the bearer token', async () => {
    setToken('ans_abc')
    respond(200, { projects: [] })
    await api.projects()
    const call = vi.mocked(fetch).mock.calls[0]
    const headers = new Headers(call[1]?.headers)
    expect(headers.get('Authorization')).toBe('Bearer ans_abc')
  })

  it('decodes the api error body', async () => {
    respond(403, { error: { code: 'forbidden', message: 'no binding', details: { project: 'payments' } } })
    await expect(api.projects()).rejects.toMatchObject({
      status: 403,
      code: 'forbidden',
      message: 'no binding',
      details: { project: 'payments' },
    })
  })

  it('clears the token and calls the handler on 401', async () => {
    setToken('ans_dead')
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    respond(401, { error: { code: 'unauthenticated' } })
    await expect(api.projects()).rejects.toBeInstanceOf(ApiError)
    expect(getStoredToken()).toBe('')
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('does not clear the session token when validating a login token', async () => {
    setToken('ans_current')
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    respond(401, { error: { code: 'unauthenticated' } })
    await expect(api.me('ans_wrong')).rejects.toBeInstanceOf(ApiError)
    expect(getStoredToken()).toBe('ans_current')
    expect(handler).not.toHaveBeenCalled()
  })

  it('treats 204 as an empty result', async () => {
    respond(204)
    await expect(request<void>('/v1/x', { method: 'DELETE' })).resolves.toBeUndefined()
  })

  it('sends the default viewer flag on identity create', async () => {
    respond(201, {
      id: 'id-1',
      name: 'alice',
      admin: false,
      default_viewer: true,
      bindings: { payments: 'viewer' },
      token: 'ans_created',
      created_at: '2026-01-01T00:00:00Z',
    })
    await api.createIdentity('alice', false, true, { payments: 'viewer' })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/identities')
    expect(call[1]?.method).toBe('POST')
    expect(JSON.parse(String(call[1]?.body))).toEqual({
      name: 'alice',
      admin: false,
      default_viewer: true,
      bindings: { payments: 'viewer' },
    })
  })

  it('sends expires_in on create and rotate', async () => {
    respond(201, { id: 'id-1', name: 'alice', token: 'ans_created', expires_at: null, expired: false })
    await api.createIdentity('alice', false, false, {}, 0)
    expect(JSON.parse(String(vi.mocked(fetch).mock.calls[0][1]?.body))).toMatchObject({ expires_in: 0 })

    respond(200, { id: 'id-1', name: 'alice', token: 'ans_rotated', expires_at: null, expired: false })
    await api.rotateIdentity('id-1', 3600)
    expect(JSON.parse(String(vi.mocked(fetch).mock.calls[0][1]?.body))).toEqual({ expires_in: 3600 })
  })

  it('starts a backup with a POST', async () => {
    respond(202, { started: true })
    await expect(api.backupRun()).resolves.toEqual({ started: true })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/backups/run')
    expect(call[1]?.method).toBe('POST')
  })

  it('decodes backup status and history', async () => {
    respond(200, {
      enabled: true,
      bucket: 'ans-backups',
      prefix: 'dev',
      schedule: '0 2 * * *',
      running: false,
      last: { started_at: '2026-11-27T02:00:00Z', finished_at: '2026-11-27T02:00:01Z', ok: true },
    })
    await expect(api.backupStatus()).resolves.toMatchObject({ enabled: true, bucket: 'ans-backups' })
    respond(200, { objects: [{ key: 'dev/a.manifest.json', size: 100, last_modified: '2026-11-27T02:00:01Z' }] })
    await expect(api.backupList()).resolves.toHaveLength(1)
  })

  it('decodes Anchorage status and envelope backup objects', async () => {
    respond(200, {
      enabled: true,
      state: 'underway',
      initialized: true,
      version: 2,
      backup: { enabled: true, last_at: '2026-12-15T10:00:00Z' },
    })
    await expect(api.anchorageStatus()).resolves.toMatchObject({
      enabled: true,
      state: 'underway',
      backup: { enabled: true },
    })
    expect(vi.mocked(fetch).mock.calls[0][0]).toBe('/v1/anchorage/status')

    respond(200, {
      objects: [{ key: 'ans-prod/latest.json', size: 123, last_modified: '2026-12-15T10:00:00Z' }],
    })
    await expect(api.anchorageBackupList()).resolves.toEqual([
      { key: 'ans-prod/latest.json', size: 123, last_modified: '2026-12-15T10:00:00Z' },
    ])
    expect(vi.mocked(fetch).mock.calls[0][0]).toBe('/v1/anchorage/backups')
  })

  it('starts key escrow and decodes its status', async () => {
    respond(202, { started: true })
    await expect(api.keyEscrowRun()).resolves.toEqual({ started: true })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/key-escrow/run')
    expect(call[1]?.method).toBe('POST')

    respond(200, {
      enabled: true,
      recipient: 'age1public',
      prefix: 'escrow',
      running: false,
      last: {
        started_at: '2026-11-27T02:00:00Z',
        finished_at: '2026-11-27T02:00:01Z',
        ok: true,
        key_sha256: 'abc',
      },
    })
    await expect(api.keyEscrowStatus()).resolves.toMatchObject({ enabled: true, recipient: 'age1public' })
  })

  it('sends the secret revision on save', async () => {
    respond(200, { project_revision: 4, secret_revision: 3 })
    await api.putSecret('payments', 'dev', 'main', 2, { user: 'app', pass: 'one' })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/dev/secrets/main')
    expect(call[1]?.method).toBe('PUT')
    expect(JSON.parse(String(call[1]?.body))).toEqual({ if_revision: 2, fields: { user: 'app', pass: 'one' } })
  })

  it('reads a single field by name', async () => {
    respond(200, { value: 'secret', revision: 3 })
    await expect(api.field('payments', 'dev', 'database', 'pass word')).resolves.toMatchObject({ value: 'secret' })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/dev/secrets/database/fields/pass%20word')
    expect(call[1]?.method).toBe('GET')
  })

  it('reads secret usages, checks refs and copies a secret', async () => {
    respond(200, {
      usages: [
        {
          kind: 'ansible',
          name: 'db-prod',
          owner: 'dba-team',
          registered_by: 'registrar',
          refs: ['payments/dev/database#password'],
        },
      ],
    })
    await expect(api.secretRefs('payments', 'dev', 'database')).resolves.toMatchObject([
      { kind: 'ansible', name: 'db-prod', registered_by: 'registrar' },
    ])
    expect(vi.mocked(fetch).mock.calls[0][0]).toBe('/v1/projects/payments/envs/dev/secrets/database/refs')

    respond(200, { ok: true })
    await expect(api.check([{ project: 'payments', env: 'dev', secret: 'database', field: 'password' }])).resolves.toEqual({ ok: true })
    const checkCall = vi.mocked(fetch).mock.calls[0]
    expect(checkCall[0]).toBe('/v1/check')
    expect(checkCall[1]?.method).toBe('POST')
    expect(JSON.parse(String(checkCall[1]?.body))).toEqual({
      refs: [{ project: 'payments', env: 'dev', secret: 'database', field: 'password' }],
    })

    respond(201, { project: 'payments', env: 'prod', secret: 'database', revision: 1, project_revision: 9 })
    await expect(api.copySecret('payments', 'dev', 'database', 'prod', 'database', true)).resolves.toMatchObject({ env: 'prod', revision: 1 })
    const copyCall = vi.mocked(fetch).mock.calls[0]
    expect(copyCall[0]).toBe('/v1/projects/payments/envs/dev/secrets/database/copy')
    expect(JSON.parse(String(copyCall[1]?.body))).toEqual({
      target_env: 'prod',
      target_secret: 'database',
      overwrite: true,
    })
  })

  it('maps status codes to an action', () => {
    expect(describeError(new ApiError(401, 'unauthenticated')).action).toBe('Sign in again.')
    expect(describeError(new ApiError(403, 'forbidden')).action).toContain('administrator')
    expect(describeError(new ApiError(404, 'not_found')).action).toContain('Refresh')
    expect(describeError(new ApiError(409, 'conflict')).action).toContain('Reload')
    expect(describeError(new ApiError(409, 'env_not_empty')).action).toContain('Delete')
    expect(describeError(new ApiError(409, 'secret_exists'))).toMatchObject({
      message: 'The target secret already exists.',
      action: 'Choose another name or enable overwrite.',
    })
    expect(describeError(new ApiError(409, 'conflict', 'already exists', { slug: 'db', suggested_slug: 'db-2' }))).toMatchObject({
      message: 'Slug db is already taken.',
      action: 'Use db-2 or choose another slug.',
    })
    expect(describeError(new ApiError(413, 'too_large')).action).toContain('smaller')
    expect(describeError(new ApiError(422, 'schema_unsupported')).action).toContain('fresh store')
    expect(describeError(new ApiError(503, 'not_ready')).action).toContain('Retry')
    expect(describeError(new Error('boom')).code).toBe('network')
  })
})

function getStoredToken(): string {
  return sessionStorage.getItem('ans.token') ?? ''
}

describe('logout', () => {
  it('removes the token', () => {
    setToken('ans_abc')
    clearToken()
    expect(sessionStorage.getItem('ans.token')).toBeNull()
  })
})

describe('audit api', () => {
  it('sends the query string to /v1/audit', async () => {
    respond(200, { events: [], next_cursor: null, retention: { max_events: 10, max_age: '1h' } })
    await expect(api.audit('limit=1&op=reveal')).resolves.toMatchObject({ events: [] })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/audit?limit=1&op=reveal')
  })

  it('omits the question mark for an empty query', async () => {
    respond(200, { events: [], next_cursor: null, retention: { max_events: 10, max_age: '1h' } })
    await api.audit('')
    expect(vi.mocked(fetch).mock.calls[0][0]).toBe('/v1/audit')
  })
})

describe('entity metadata api', () => {
  it('sends slug, display name and metadata on create', async () => {
    respond(201, { name: 'payments', slug: 'payments', display_name: 'Payments', revision: 1 })
    await api.createProject({ slug: 'payments', displayName: 'Payments', description: 'Money', owner: 'team', tags: ['prod'] })
    let call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects')
    expect(JSON.parse(String(call[1]?.body))).toEqual({
      slug: 'payments', display_name: 'Payments', description: 'Money', owner: 'team', tags: ['prod'],
    })

    respond(201, { project: 'payments', env: 'prod', slug: 'prod', display_name: 'Production', revision: 2 })
    await api.createEnv('payments', { slug: 'prod', displayName: 'Production', description: 'Live', owner: 'ops', tags: ['live'] })
    call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs')
    expect(JSON.parse(String(call[1]?.body))).toEqual({
      slug: 'prod', display_name: 'Production', description: 'Live', owner: 'ops', tags: ['live'],
    })

    respond(201, { project: 'payments', env: 'prod', secret: 'db', slug: 'db', display_name: 'Database', revision: 1, project_revision: 3 })
    await api.createSecret('payments', 'prod', { slug: 'db', displayName: 'Database', owner: 'dba', tags: ['pg'], fields: { a: '1' } })
    call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/prod/secrets')
    expect(JSON.parse(String(call[1]?.body))).toEqual({
      slug: 'db', display_name: 'Database', description: undefined, owner: 'dba', tags: ['pg'], fields: { a: '1' },
    })
  })

  it('patches metadata on project, env and secret', async () => {
    respond(200, { project: 'payments', slug: 'payments', display_name: 'Payments' })
    await api.updateProjectMetadata('payments', { display_name: 'Payments' })
    let call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments')
    expect(call[1]?.method).toBe('PATCH')
    expect(JSON.parse(String(call[1]?.body))).toEqual({ display_name: 'Payments' })

    respond(200, { project: 'payments', env: 'dev', slug: 'dev', display_name: 'Development' })
    await api.updateEnvMetadata('payments', 'dev', { owner: 'ops' })
    call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/dev')
    expect(call[1]?.method).toBe('PATCH')

    respond(200, { project: 'payments', env: 'dev', secret: 'db', slug: 'db', display_name: 'Database' })
    await api.updateSecretMetadata('payments', 'dev', 'db', { description: 'Primary', tags: ['pg'] })
    call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/dev/secrets/db')
    expect(call[1]?.method).toBe('PATCH')
    expect(JSON.parse(String(call[1]?.body))).toEqual({ description: 'Primary', tags: ['pg'] })
  })
})

describe('secret create', () => {
  it('sends fields in the create request', async () => {
    respond(201, { project: 'payments', secret: 'database', revision: 1, project_revision: 2 })
    await api.createSecret('payments', 'dev', 'database', { user: 'app', pass: 'one' })
    const call = vi.mocked(fetch).mock.calls[0]
    expect(call[0]).toBe('/v1/projects/payments/envs/dev/secrets')
    expect(JSON.parse(String(call[1]?.body))).toEqual({
      name: 'database',
      fields: { user: 'app', pass: 'one' },
    })
  })

  it('omits an empty fields object', async () => {
    respond(201, { project: 'payments', secret: 'database', revision: 1, project_revision: 2 })
    await api.createSecret('payments', 'dev', 'database')
    const call = vi.mocked(fetch).mock.calls[0]
    expect(JSON.parse(String(call[1]?.body))).toEqual({ name: 'database' })
  })
})

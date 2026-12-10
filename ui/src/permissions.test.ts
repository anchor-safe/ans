import { describe, expect, it } from 'vitest'
import type { Me } from './api'
import {
  canCreateProject,
  canCreateSecret,
  canEdit,
  canEditEnv,
  canEditSecret,
  canView,
  canViewSecret,
  describeBindings,
  envRole,
  isAdmin,
  isDefaultViewer,
  roleFor,
} from './permissions'

function me(overrides: Partial<Me> = {}): Me {
  return { name: 'alice', root: false, admin: false, bindings: {}, ...overrides }
}

describe('role helpers', () => {
  it('treats the root and admin identities as administrators', () => {
    expect(isAdmin(me({ root: true }))).toBe(true)
    expect(isAdmin(me({ admin: true }))).toBe(true)
    expect(isAdmin(me())).toBe(false)
    expect(isAdmin(null)).toBe(false)
  })

  it('grants admins editing on every project, environment and secret', () => {
    expect(roleFor(me({ admin: true }), 'payments', 'dev')).toBe('editor')
    expect(roleFor(me({ root: true }), 'payments', 'dev', 'database')).toBe('editor')
    expect(canEdit(me({ root: true }), 'anything')).toBe(true)
    expect(canEditEnv(me({ root: true }), 'payments', 'dev')).toBe(true)
    expect(canEditSecret(me({ root: true }), 'payments', 'dev', 'database')).toBe(true)
  })

  it('reads project bindings', () => {
    const viewer = me({ bindings: { billing: 'viewer' } })
    expect(envRole(viewer, 'billing', 'prod')).toBe('viewer')
    expect(canView(viewer, 'billing')).toBe(true)
    expect(canEdit(viewer, 'billing')).toBe(false)
    expect(canView(viewer, 'payments')).toBe(false)
  })

  it('keeps environment bindings scoped to their environment', () => {
    const viewer = me({ bindings: { 'payments/dev': 'viewer' } })
    expect(canView(viewer, 'payments')).toBe(true)
    expect(canEdit(viewer, 'payments')).toBe(false)
    expect(envRole(viewer, 'payments', 'dev')).toBe('viewer')
    expect(envRole(viewer, 'payments', 'prod')).toBeNull()
    expect(canEditEnv(viewer, 'payments', 'dev')).toBe(false)
  })

  it('keeps secret-only bindings scoped to their secret', () => {
    const viewer = me({ bindings: { 'payments/dev/database': 'viewer' } })
    expect(canView(viewer, 'payments')).toBe(true)
    expect(canEdit(viewer, 'payments')).toBe(false)
    expect(canViewSecret(viewer, 'payments', 'dev', 'database')).toBe(true)
    expect(canEditSecret(viewer, 'payments', 'dev', 'database')).toBe(false)
    expect(canViewSecret(viewer, 'payments', 'dev', 'api')).toBe(false)
  })

  it('adds project, environment and secret roles without downgrading', () => {
    const editor = me({ bindings: { payments: 'viewer', 'payments/dev/database': 'editor' } })
    expect(roleFor(editor, 'payments', 'dev', 'database')).toBe('editor')
    expect(canEditSecret(editor, 'payments', 'dev', 'database')).toBe(true)

    const projectEditor = me({ bindings: { payments: 'editor', 'payments/dev/database': 'viewer' } })
    expect(roleFor(projectEditor, 'payments', 'dev', 'database')).toBe('editor')
    expect(canEditSecret(projectEditor, 'payments', 'dev', 'api')).toBe(true)

    const envEditor = me({ bindings: { 'payments/dev': 'editor', 'payments/dev/database': 'viewer' } })
    expect(roleFor(envEditor, 'payments', 'dev', 'database')).toBe('editor')
    expect(roleFor(envEditor, 'payments', 'prod', 'database')).toBeNull()
  })

  it('treats default viewers as readers everywhere', () => {
    const viewer = me({ default_viewer: true })
    expect(isDefaultViewer(viewer)).toBe(true)
    expect(isDefaultViewer(me())).toBe(false)
    expect(isDefaultViewer(null)).toBe(false)
    expect(roleFor(viewer, 'payments', 'dev')).toBe('viewer')
    expect(roleFor(viewer, 'payments', 'dev', 'database')).toBe('viewer')
    expect(canView(viewer, 'anything')).toBe(true)
    expect(canViewSecret(viewer, 'payments', 'dev', 'database')).toBe(true)
    expect(canEdit(viewer, 'payments')).toBe(false)
    expect(canEditSecret(viewer, 'payments', 'dev', 'database')).toBe(false)
    expect(canCreateSecret(viewer, 'payments', 'dev')).toBe(false)
  })

  it('lets editor bindings override the default viewer', () => {
    const projectEditor = me({ default_viewer: true, bindings: { payments: 'editor' } })
    expect(roleFor(projectEditor, 'payments', 'dev')).toBe('editor')
    expect(canEdit(projectEditor, 'payments')).toBe(true)
    expect(canEditSecret(projectEditor, 'payments', 'dev', 'any')).toBe(true)
    expect(canCreateSecret(projectEditor, 'payments', 'dev')).toBe(true)
    expect(roleFor(projectEditor, 'billing', 'dev')).toBe('viewer')
    expect(canEdit(projectEditor, 'billing')).toBe(false)

    const envEditor = me({ default_viewer: true, bindings: { 'payments/dev': 'editor' } })
    expect(roleFor(envEditor, 'payments', 'dev')).toBe('editor')
    expect(canEdit(envEditor, 'payments')).toBe(false)
    expect(canEditSecret(envEditor, 'payments', 'dev', 'api')).toBe(true)
    expect(canCreateSecret(envEditor, 'payments', 'dev')).toBe(true)
    expect(roleFor(envEditor, 'payments', 'prod')).toBe('viewer')
    expect(canCreateSecret(envEditor, 'payments', 'prod')).toBe(false)
  })

  it('decides who can create projects and secrets', () => {
    expect(canCreateProject(me({ admin: true }))).toBe(true)
    expect(canCreateProject(me())).toBe(false)
    expect(canCreateSecret(me({ bindings: { payments: 'editor' } }), 'payments', 'dev')).toBe(true)
    expect(canCreateSecret(me({ bindings: { 'payments/dev': 'editor' } }), 'payments', 'dev')).toBe(true)
    expect(canCreateSecret(me({ bindings: { 'payments/dev/database': 'editor' } }), 'payments', 'dev')).toBe(false)
    expect(canCreateSecret(me({ bindings: { payments: 'viewer' } }), 'payments', 'dev')).toBe(false)
    expect(canCreateSecret(me({ bindings: { 'payments/dev': 'viewer' } }), 'payments', 'dev')).toBe(false)
  })

  it('ignores unknown roles', () => {
    expect(roleFor(me({ bindings: { payments: 'owner' } }), 'payments', 'dev')).toBeNull()
  })

  it('formats bindings deterministically', () => {
    expect(describeBindings({})).toBe('no project bindings')
    expect(describeBindings({ payments: 'editor', 'payments/dev/database': 'viewer' })).toBe(
      'payments:editor, payments/dev/database:viewer',
    )
  })
})

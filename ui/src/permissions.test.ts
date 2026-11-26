import { describe, expect, it } from 'vitest'
import type { Me } from './api'
import {
  canCreateProject,
  canCreateSecret,
  canEdit,
  canEditSecret,
  canView,
  canViewSecret,
  describeBindings,
  isAdmin,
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

  it('grants admins editing on every project and secret', () => {
    expect(roleFor(me({ admin: true }), 'payments')).toBe('editor')
    expect(roleFor(me({ root: true }), 'payments', 'database')).toBe('editor')
    expect(canEdit(me({ root: true }), 'anything')).toBe(true)
    expect(canEditSecret(me({ root: true }), 'payments', 'database')).toBe(true)
  })

  it('reads project bindings', () => {
    const viewer = me({ bindings: { billing: 'viewer' } })
    expect(roleFor(viewer, 'billing')).toBe('viewer')
    expect(canView(viewer, 'billing')).toBe(true)
    expect(canEdit(viewer, 'billing')).toBe(false)
    expect(canView(viewer, 'payments')).toBe(false)
  })

  it('keeps secret-only bindings scoped to their secret', () => {
    const viewer = me({ bindings: { 'payments/database': 'viewer' } })
    expect(canView(viewer, 'payments')).toBe(true)
    expect(canEdit(viewer, 'payments')).toBe(false)
    expect(canViewSecret(viewer, 'payments', 'database')).toBe(true)
    expect(canEditSecret(viewer, 'payments', 'database')).toBe(false)
    expect(canViewSecret(viewer, 'payments', 'api')).toBe(false)
  })

  it('adds project and secret roles without downgrading', () => {
    const editor = me({ bindings: { payments: 'viewer', 'payments/database': 'editor' } })
    expect(roleFor(editor, 'payments', 'database')).toBe('editor')
    expect(canEditSecret(editor, 'payments', 'database')).toBe(true)

    const projectEditor = me({ bindings: { payments: 'editor', 'payments/database': 'viewer' } })
    expect(roleFor(projectEditor, 'payments', 'database')).toBe('editor')
    expect(canEditSecret(projectEditor, 'payments', 'api')).toBe(true)
  })

  it('decides who can create projects and secrets', () => {
    expect(canCreateProject(me({ admin: true }))).toBe(true)
    expect(canCreateProject(me())).toBe(false)
    expect(canCreateSecret(me({ bindings: { payments: 'editor' } }), 'payments')).toBe(true)
    expect(canCreateSecret(me({ bindings: { 'payments/database': 'editor' } }), 'payments')).toBe(true)
    expect(canCreateSecret(me({ bindings: { payments: 'viewer' } }), 'payments')).toBe(false)
    expect(canCreateSecret(me({ bindings: { 'payments/database': 'viewer' } }), 'payments')).toBe(false)
  })

  it('ignores unknown roles', () => {
    expect(roleFor(me({ bindings: { payments: 'owner' } }), 'payments')).toBeNull()
  })

  it('formats bindings deterministically', () => {
    expect(describeBindings({})).toBe('no project bindings')
    expect(describeBindings({ payments: 'editor', 'payments/database': 'viewer' })).toBe(
      'payments:editor, payments/database:viewer',
    )
  })
})

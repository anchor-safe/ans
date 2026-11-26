import { describe, expect, it } from 'vitest'
import type { Me } from './api'
import { canEdit, canView, describeBindings, isAdmin, roleFor } from './permissions'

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

  it('grants admins editing on every project', () => {
    expect(roleFor(me({ admin: true }), 'payments')).toBe('editor')
    expect(canEdit(me({ root: true }), 'anything')).toBe(true)
  })

  it('reads the project binding for scoped identities', () => {
    const viewer = me({ bindings: { billing: 'viewer' } })
    expect(roleFor(viewer, 'billing')).toBe('viewer')
    expect(canView(viewer, 'billing')).toBe(true)
    expect(canEdit(viewer, 'billing')).toBe(false)
    expect(canView(viewer, 'payments')).toBe(false)
  })

  it('lets editors write only inside their projects', () => {
    const editor = me({ bindings: { payments: 'editor' } })
    expect(canEdit(editor, 'payments')).toBe(true)
    expect(canEdit(editor, 'billing')).toBe(false)
  })

  it('ignores unknown roles', () => {
    expect(roleFor(me({ bindings: { payments: 'owner' } }), 'payments')).toBeNull()
  })

  it('formats bindings deterministically', () => {
    expect(describeBindings({})).toBe('no project bindings')
    expect(describeBindings({ payments: 'editor', billing: 'viewer' })).toBe('billing:viewer, payments:editor')
  })
})

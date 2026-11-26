import type { Me } from './api'

export type Role = 'viewer' | 'editor'

export interface MeOutlet {
  me: Me | null
  loading: boolean
}

export function isAdmin(me: Me | null): boolean {
  return me !== null && (me.root || me.admin)
}

export function roleFor(me: Me | null, project: string): Role | null {
  if (me === null) {
    return null
  }
  if (me.root || me.admin) {
    return 'editor'
  }
  const role = me.bindings[project]
  return role === 'editor' || role === 'viewer' ? role : null
}

export function canView(me: Me | null, project: string): boolean {
  return roleFor(me, project) !== null
}

export function canEdit(me: Me | null, project: string): boolean {
  return roleFor(me, project) === 'editor'
}

export function describeBindings(bindings: Record<string, string>): string {
  const entries = Object.entries(bindings).sort(([a], [b]) => a.localeCompare(b))
  if (entries.length === 0) {
    return 'no project bindings'
  }
  return entries.map(([project, role]) => `${project}:${role}`).join(', ')
}

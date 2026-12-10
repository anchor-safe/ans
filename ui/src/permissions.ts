import type { ErrorDescription, Me } from './api'

export type Role = 'viewer' | 'editor'

export interface MeOutlet {
  me: Me | null
  loading: boolean
  error?: ErrorDescription | null
}

export function isAdmin(me: Me | null): boolean {
  return me !== null && (me.root || me.admin)
}

export function isDefaultViewer(me: Me | null): boolean {
  return me !== null && me.default_viewer === true
}

function rank(role: Role | null | undefined): number {
  return role === 'editor' ? 2 : role === 'viewer' ? 1 : 0
}

function strongest(a: Role | null, b: Role | null): Role | null {
  return rank(b) > rank(a) ? b : a
}

function binding(me: Me | null, scope: string): Role | null {
  if (me === null) {
    return null
  }
  const role = me.bindings[scope]
  return role === 'editor' || role === 'viewer' ? role : null
}

export function projectRole(me: Me | null, project: string): Role | null {
  return binding(me, project)
}

/** Effective role on one environment: the strongest project or env grant. */
export function envRole(me: Me | null, project: string, env: string): Role | null {
  if (isAdmin(me)) {
    return 'editor'
  }
  const inherited = projectRole(me, project) ?? (isDefaultViewer(me) ? 'viewer' : null)
  return strongest(inherited, binding(me, `${project}/${env}`))
}

/** Effective role on one secret: the strongest project, env or secret grant. */
export function roleFor(me: Me | null, project: string, env: string, secret?: string): Role | null {
  if (isAdmin(me)) {
    return 'editor'
  }
  const inherited = envRole(me, project, env)
  if (secret === undefined) {
    return inherited
  }
  return strongest(inherited, binding(me, `${project}/${env}/${secret}`))
}

/** A project is visible through the viewer baseline, a project binding or any secret binding. */
export function canView(me: Me | null, project: string): boolean {
  if (isAdmin(me) || isDefaultViewer(me)) {
    return true
  }
  if (projectRole(me, project) !== null) {
    return true
  }
  const prefix = `${project}/`
  return me !== null && Object.keys(me.bindings).some((scope) => scope.startsWith(prefix))
}

export function canEdit(me: Me | null, project: string): boolean {
  return isAdmin(me) || projectRole(me, project) === 'editor'
}

export function canEditEnv(me: Me | null, project: string, env: string): boolean {
  return isAdmin(me) || envRole(me, project, env) === 'editor'
}

export function canViewSecret(me: Me | null, project: string, env: string, secret: string): boolean {
  return roleFor(me, project, env, secret) !== null
}

export function canEditSecret(me: Me | null, project: string, env: string, secret: string): boolean {
  return roleFor(me, project, env, secret) === 'editor'
}

export function canCreateProject(me: Me | null): boolean {
  return isAdmin(me)
}

/**
 * Creating a secret needs a project editor or at least one secret editor
 * binding in the project; the backend still enforces the exact name.
 */
export function canCreateSecret(me: Me | null, project: string, env: string): boolean {
  if (canEdit(me, project)) {
    return true
  }
  return isAdmin(me) || binding(me, `${project}/${env}`) === 'editor'
}

export function describeBindings(bindings: Record<string, string>): string {
  const entries = Object.entries(bindings).sort(([a], [b]) => a.localeCompare(b))
  if (entries.length === 0) {
    return 'no project bindings'
  }
  return entries.map(([scope, role]) => `${scope}:${role}`).join(', ')
}

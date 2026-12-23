import { useEffect, useState, type ReactNode } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { api, type ProjectSummary } from '../api'
import { clearToken } from '../auth'
import { useApi } from '../hooks/useApi'
import { initials } from '../format'
import { isAdmin, type MeOutlet } from '../permissions'
import { ArrowRightIcon, ChevronDownIcon, CloudIcon, GridIcon, KeyIcon, PulseIcon, ShieldIcon } from './icons'
import { HarborBadge, HarborMark } from './Brand'
import QuickOpen from './QuickOpen'
import { ThemeToggle } from './ThemeToggle'
import { Badge, RoleBadge, cx } from './ui'

interface Crumb {
  label: string
  to?: string
}

export function breadcrumbs(pathname: string): Crumb[] {
  const parts = pathname
    .split('/')
    .filter(Boolean)
    .map((part) => decodeURIComponent(part))
  if (parts[0] === 'access') {
    return [{ label: 'Access' }]
  }
  if (parts[0] === 'operations') {
    return [{ label: "Crow's Nest" }]
  }
  if (parts[0] === 'backups') {
    return [{ label: 'Backups' }]
  }
  if (parts[0] === 'audit') {
    return [{ label: 'Audit' }]
  }
  const crumbs: Crumb[] = [{ label: 'Projects', to: '/projects' }]
  if (parts[0] === 'projects' && parts[1] !== undefined) {
    crumbs.push({ label: parts[1], to: `/projects/${encodeURIComponent(parts[1])}` })
    if (parts[2] === 'envs' && parts[3] !== undefined) {
      crumbs.push({
        label: parts[3],
        to: `/projects/${encodeURIComponent(parts[1])}/envs/${encodeURIComponent(parts[3])}`,
      })
      if (parts[4] === 'secrets' && parts[5] !== undefined) {
        crumbs.push({ label: parts[5] })
      }
    }
  }
  return crumbs
}

function ProjectTree({ projects }: { projects: ProjectSummary[] }) {
  const location = useLocation()
  const parts = location.pathname.split('/').filter(Boolean)
  const activeProject = parts[0] === 'projects' && parts[1] !== undefined ? decodeURIComponent(parts[1]) : ''
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})

  useEffect(() => {
    if (activeProject === '') {
      return
    }
    setExpanded((current) => (current[activeProject] === true ? current : { ...current, [activeProject]: true }))
  }, [activeProject])

  return (
    <div className="mt-1 min-h-0 flex-1 space-y-0.5 overflow-y-auto">
      {projects.map((project) => {
        const envs = project.envs ?? []
        const projectSlug = project.slug ?? project.name
        const projectName = project.display_name ?? projectSlug
        const isActiveProject = projectSlug === activeProject
        const isExpanded = expanded[project.name] === true
        return (
          <div key={project.name}>
            <div className={cx('flex items-center gap-0.5 rounded-control', isActiveProject && 'bg-white/[0.07]')}>
              {envs.length > 0 ? (
                <button
                  type="button"
                  aria-label={isExpanded ? `Collapse ${project.name}` : `Expand ${project.name}`}
                  aria-expanded={isExpanded}
                  onClick={() => setExpanded((current) => ({ ...current, [project.name]: !isExpanded }))}
                  className="grid h-6 w-6 shrink-0 place-items-center rounded-control text-slate-500 transition-colors hover:bg-white/5 hover:text-slate-200"
                >
                  <ChevronDownIcon className={cx('h-3.5 w-3.5 transition-transform', !isExpanded && '-rotate-90')} />
                </button>
              ) : (
                <span className="h-6 w-6 shrink-0" />
              )}
              <NavLink
                end
                to={`/projects/${encodeURIComponent(projectSlug)}`}
                className={({ isActive }) =>
                  cx(
                    'flex min-w-0 flex-1 items-center gap-2 rounded-control px-1.5 py-1.5 text-xs transition-colors',
                    isActive || isActiveProject ? 'text-white' : 'text-slate-400 hover:bg-white/5 hover:text-slate-100',
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <span className={cx('h-1.5 w-1.5 shrink-0 rounded-full', isActive || isActiveProject ? 'bg-accent-soft' : 'bg-slate-600')} />
                    <span className="min-w-0 flex-1 truncate" title={projectSlug}>{projectName}</span>
                    <span className="ml-auto text-[10px] text-slate-500">{project.secret_count}</span>
                  </>
                )}
              </NavLink>
            </div>
            {isExpanded &&
              envs.map((env) => {
                const envSlug = env.slug ?? env.name
                const envName = env.display_name ?? envSlug
                return (
                <NavLink
                  key={env.name}
                  to={`/projects/${encodeURIComponent(projectSlug)}/envs/${encodeURIComponent(envSlug)}`}
                  title={envSlug}
                  className={({ isActive }) =>
                    cx(
                      'ml-[18px] flex items-center gap-2 border-l border-white/10 py-1 pl-3 pr-2 text-xs transition-colors',
                      isActive ? 'bg-white/[0.06] text-white' : 'text-slate-400 hover:bg-white/5 hover:text-slate-100',
                    )
                  }
                >
                  <span className="min-w-0 flex-1 truncate">{envName}</span>
                  <span className="ml-auto text-[10px] text-slate-500">{env.secret_count}</span>
                </NavLink>
                )
              })}
          </div>
        )
      })}
    </div>
  )
}

function NavItem({ to, icon, label, count }: { to: string; icon: ReactNode; label: string; count?: number }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        cx(
          'flex items-center gap-2.5 rounded-control px-3 py-2 text-sm transition-colors',
          isActive ? 'bg-white/10 text-white' : 'text-slate-400 hover:bg-white/5 hover:text-white',
        )
      }
    >
      {icon}
      <span>{label}</span>
      {count !== undefined && <span className="ml-auto rounded-full bg-white/5 px-1.5 text-2xs text-slate-500">{count}</span>}
    </NavLink>
  )
}

function MobileNavLink({ to, label }: { to: string; label: string }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        cx(
          'rounded-control px-3 py-1.5 text-xs font-medium transition-colors',
          isActive ? 'bg-surface-muted text-ink' : 'text-muted hover:bg-surface-muted hover:text-ink',
        )
      }
    >
      {label}
    </NavLink>
  )
}

export default function Layout() {
  const location = useLocation()
  const navigate = useNavigate()
  const me = useApi(() => api.me(), [])
  const projects = useApi(() => api.projects(), [])
  const outlet: MeOutlet = { me: me.data, loading: me.loading, error: me.error }
  const admin = isAdmin(me.data)
  const crumbs = breadcrumbs(location.pathname)
  const pageKey = location.pathname.startsWith('/projects/')
    ? location.pathname.split('/').slice(0, 3).join('/')
    : location.pathname
  const projectList = projects.data === null ? [] : [...projects.data].sort((a, b) => a.name.localeCompare(b.name))

  function signOut() {
    clearToken()
    navigate('/login', { replace: true })
  }

  return (
    <div className="min-h-screen bg-canvas">
      <div className="lg:grid lg:grid-cols-[248px_minmax(0,1fr)]">
        <aside className="hidden border-r border-white/5 bg-sidebar lg:sticky lg:top-0 lg:flex lg:h-screen lg:flex-col lg:px-3 lg:py-4">
          <NavLink to="/projects" className="flex items-center gap-2.5 px-2 pb-4">
            <span className="grid h-9 w-9 place-items-center rounded-[11px] border border-white/10 bg-white/5 text-harbor">
              <HarborMark className="h-6 w-6" />
            </span>
            <span>
              <span className="block text-sm font-semibold text-white">Anchor Safe</span>
              <span className="block text-[10px] uppercase tracking-[0.14em] text-slate-500">secret infrastructure</span>
            </span>
          </NavLink>

          <div className="mb-4 flex items-center gap-2.5 rounded-control border border-white/10 bg-white/5 px-3 py-2">
            <span className="grid h-7 w-7 shrink-0 place-items-center rounded-[8px] border border-white/10 bg-sidebar-soft text-[10px] font-bold text-harbor">
              {initials(me.data?.name ?? '')}
            </span>
            <span className="min-w-0">
              <span className="block truncate text-xs font-semibold text-slate-100">{me.data?.name ?? 'Loading…'}</span>
              <span className="block truncate text-[10px] text-slate-500">
                {me.data?.root === true ? 'root · break-glass' : me.data?.admin === true ? 'workspace admin' : 'scoped token'}
              </span>
            </span>
            <ThemeToggle tone="sidebar" className="ml-auto" />
          </div>

          <nav aria-label="Main" className="grid gap-0.5">
            <NavItem to="/projects" icon={<GridIcon className="h-4 w-4" />} label="Projects" count={projects.data?.length} />
            {admin && <NavItem to="/audit" icon={<PulseIcon className="h-4 w-4" />} label="Audit" />}
            {admin && <NavItem to="/access" icon={<KeyIcon className="h-4 w-4" />} label="Access" />}
            {admin && <NavItem to="/backups" icon={<CloudIcon className="h-4 w-4" />} label="Backups" />}
            {admin && <NavItem to="/operations" icon={<ShieldIcon className="h-4 w-4" />} label="Crow's Nest" />}
          </nav>

          <p className="mt-5 px-2 text-[10px] font-semibold uppercase tracking-[0.12em] text-slate-600">Projects</p>
          {projects.loading && projectList.length === 0 && <p className="mt-2 px-3 py-2 text-xs text-slate-500">Loading…</p>}
          {projects.error !== null && projects.data === null && (
            <button
              type="button"
              onClick={projects.reload}
              className="mt-1 w-full rounded-control px-3 py-2 text-left text-xs text-slate-400 hover:bg-white/5 hover:text-white"
            >
              Projects unavailable · retry
            </button>
          )}
          <ProjectTree projects={projectList} />
          {projects.data !== null && projectList.length === 0 && (
            <p className="px-3 py-2 text-xs text-slate-500">No visible projects.</p>
          )}

          <div className="mt-3 border-t border-white/10 pt-2">
            <button
              type="button"
              onClick={signOut}
              className="flex w-full items-center justify-between rounded-control px-3 py-2 text-xs text-slate-400 transition-colors hover:bg-white/5 hover:text-white"
            >
              Sign out
              <ArrowRightIcon className="h-3.5 w-3.5" />
            </button>
          </div>
        </aside>

        <div className="min-w-0">
          <header className="sticky top-0 z-20 border-b border-line bg-surface/85 backdrop-blur">
            <div className="flex h-16 items-center gap-3 px-4 sm:px-6 lg:px-8">
              <NavLink to="/projects" className="flex items-center gap-2 lg:hidden">
                <HarborBadge className="h-8 w-8" />
                <span className="text-sm font-semibold text-ink">Anchor Safe</span>
              </NavLink>

              <nav aria-label="Breadcrumb" className="hidden min-w-0 items-center gap-1.5 text-xs text-muted sm:flex">
                {crumbs.map((crumb, index) => {
                  const last = index === crumbs.length - 1
                  return (
                    <span key={`${crumb.label}-${index}`} className="flex min-w-0 items-center gap-1.5">
                      {index > 0 && <span className="text-line-strong">/</span>}
                      {crumb.to !== undefined && !last ? (
                        <Link to={crumb.to} className="truncate transition-colors hover:text-ink">
                          {crumb.label}
                        </Link>
                      ) : (
                        <span className={cx('truncate', last && 'font-medium text-ink')}>{crumb.label}</span>
                      )}
                    </span>
                  )
                })}
              </nav>

              <div className="ml-auto flex items-center gap-2">
                <QuickOpen projects={projectList} />
                <ThemeToggle className="lg:hidden" />
                {me.data !== null &&
                  (me.data.root || me.data.admin ? <RoleBadge role="admin" /> : <Badge tone="accent">scoped token</Badge>)}
                <button
                  type="button"
                  onClick={signOut}
                  className="rounded-control px-2 py-1 text-xs text-muted transition-colors hover:bg-surface-muted hover:text-ink lg:hidden"
                >
                  Sign out
                </button>
              </div>
            </div>

            <nav aria-label="Main" className="flex gap-1 overflow-x-auto border-t border-line px-3 py-2 lg:hidden">
              <MobileNavLink to="/projects" label="Projects" />
              {admin && <MobileNavLink to="/audit" label="Audit" />}
              {admin && <MobileNavLink to="/access" label="Access" />}
              {admin && <MobileNavLink to="/backups" label="Backups" />}
              {admin && <MobileNavLink to="/operations" label="Crow's Nest" />}
            </nav>
          </header>

          <main className="mx-auto w-full max-w-6xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
            {me.error !== null && (
              <div role="alert" className="mb-5 flex flex-wrap items-center gap-2 rounded-card border border-warn/30 bg-warn-soft p-3 text-sm text-warn">
                <span className="font-medium">{me.error.message}</span>
                <span>{me.error.action}</span>
                <button type="button" onClick={me.reload} className="underline underline-offset-2">
                  Retry
                </button>
              </div>
            )}
            <div key={pageKey} className="page-enter">
              <Outlet context={outlet} />
            </div>
          </main>
        </div>
      </div>
    </div>
  )
}

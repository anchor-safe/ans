import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { clearToken } from '../auth'
import { useApi } from '../hooks/useApi'
import { isAdmin, type MeOutlet } from '../permissions'

export default function Layout() {
  const navigate = useNavigate()
  const me = useApi(() => api.me(), [])
  const outlet: MeOutlet = { me: me.data, loading: me.loading }

  function signOut() {
    clearToken()
    navigate('/login', { replace: true })
  }

  return (
    <div className="min-h-screen bg-slate-50">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-3">
          <div className="flex items-center gap-6">
            <span className="text-base font-semibold text-slate-900">Anchor Safe</span>
            <nav className="flex gap-4 text-sm">
              <NavLink
                to="/projects"
                className={({ isActive }) => (isActive ? 'font-medium text-slate-900' : 'text-slate-600 hover:text-slate-900')}
              >
                Projects
              </NavLink>
              {isAdmin(me.data) && (
                <NavLink
                  to="/access"
                  className={({ isActive }) => (isActive ? 'font-medium text-slate-900' : 'text-slate-600 hover:text-slate-900')}
                >
                  Access
                </NavLink>
              )}
            </nav>
          </div>
          <div className="flex items-center gap-4 text-sm text-slate-600">
            <span>{me.data?.name ?? ''}</span>
            <button
              type="button"
              onClick={signOut}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              Sign out
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-5xl px-4 py-6">
        {me.error !== null && (
          <div role="alert" className="mb-4 rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
            <span className="font-medium">{me.error.message}</span> {me.error.action}
            <button type="button" onClick={me.reload} className="ml-2 underline">
              Retry
            </button>
          </div>
        )}
        <Outlet context={outlet} />
      </main>
    </div>
  )
}

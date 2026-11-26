import type { ReactElement } from 'react'
import { Navigate, useOutletContext } from 'react-router-dom'
import { isAdmin, type MeOutlet } from '../permissions'

export default function RequireAdmin({ children }: { children: ReactElement }) {
  const outlet = useOutletContext<MeOutlet | undefined>()
  if (outlet === undefined || outlet.loading) {
    return <p className="text-sm text-slate-500">Loading…</p>
  }
  if (!isAdmin(outlet.me)) {
    return <Navigate to="/projects" replace />
  }
  return children
}

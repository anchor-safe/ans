import type { ReactElement } from 'react'
import { Navigate, useOutletContext } from 'react-router-dom'
import { isAdmin, type MeOutlet } from '../permissions'
import { Loading } from './States'

export default function RequireAdmin({ children }: { children: ReactElement }) {
  const outlet = useOutletContext<MeOutlet | undefined>()
  if (outlet === undefined) {
    return <Loading label="Checking access…" />
  }
  if (outlet.me === null) {
    if (outlet.loading || (outlet.error ?? null) === null) {
      return <Loading label="Checking access…" />
    }
    return <Navigate to="/projects" replace />
  }
  if (!isAdmin(outlet.me)) {
    return <Navigate to="/projects" replace />
  }
  return children
}

import { useEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router-dom'
import { pendingRequests, usePendingRequests } from '../progress'
import { HarborBadge } from './Brand'

const THRESHOLD_MS = 350
const MIN_VISIBLE_MS = 250

// RoutePreloader shows the single Harbor preloader only when a route change is
// still waiting on data after the threshold. Fast loads never see it.
export function RoutePreloader() {
  const location = useLocation()
  const pending = usePendingRequests()
  const [visible, setVisible] = useState(false)
  const shownAt = useRef(0)
  const first = useRef(true)

  useEffect(() => {
    if (first.current) {
      first.current = false
      return
    }
    setVisible(false)
    const timer = window.setTimeout(() => {
      if (pendingRequests() > 0) {
        shownAt.current = Date.now()
        setVisible(true)
      }
    }, THRESHOLD_MS)
    return () => window.clearTimeout(timer)
  }, [location.pathname])

  useEffect(() => {
    if (!visible || pending > 0) {
      return
    }
    const wait = Math.max(0, MIN_VISIBLE_MS - (Date.now() - shownAt.current))
    const timer = window.setTimeout(() => setVisible(false), wait)
    return () => window.clearTimeout(timer)
  }, [pending, visible])

  if (!visible) {
    return null
  }
  return (
    <div className="preloader" role="status" aria-live="polite">
      <div className="preloader-card">
        <div className="preloader-ring">
          <HarborBadge className="h-16 w-16" />
        </div>
        <span className="sr-only">Loading</span>
      </div>
    </div>
  )
}

export default RoutePreloader

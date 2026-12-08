import { useEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router-dom'

// RouteProgress is the thin navigation bar. It appears on a path change and
// clears quickly so it never implies a blocked UI.
export function RouteProgress() {
  const location = useLocation()
  const [visible, setVisible] = useState(false)
  const first = useRef(true)

  useEffect(() => {
    if (first.current) {
      first.current = false
      return
    }
    setVisible(true)
    const timer = window.setTimeout(() => setVisible(false), 320)
    return () => window.clearTimeout(timer)
  }, [location.pathname])

  if (!visible) {
    return null
  }
  return (
    <div className="route-progress" aria-hidden="true">
      <div className="route-progress-bar" />
    </div>
  )
}

export default RouteProgress

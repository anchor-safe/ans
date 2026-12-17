import { useEffect } from 'react'
import { useLocation } from 'react-router-dom'

const DISCARD_PROMPT = 'Discard unsaved changes?'

/**
 * Warn before losing edits on browser unload and internal link navigation.
 * Back/forward navigation is not intercepted because the app uses the
 * declarative BrowserRouter; reload/close and link clicks are covered.
 */
export function useUnsavedChanges(dirty: boolean): void {
  const location = useLocation()

  useEffect(() => {
    if (!dirty) {
      return
    }
    function onBeforeUnload(event: BeforeUnloadEvent) {
      event.preventDefault()
      event.returnValue = ''
    }
    function onClick(event: MouseEvent) {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      ) {
        return
      }
      const target = event.target
      if (!(target instanceof Element)) {
        return
      }
      const anchor = target.closest('a[href]')
      if (!(anchor instanceof HTMLAnchorElement)) {
        return
      }
      if (anchor.target === '_blank' || anchor.hasAttribute('download')) {
        return
      }
      const url = new URL(anchor.href, window.location.href)
      if (url.origin !== window.location.origin) {
        return
      }
      if (
        url.pathname === window.location.pathname &&
        url.search === window.location.search &&
        url.hash === location.hash
      ) {
        return
      }
      if (!window.confirm(DISCARD_PROMPT)) {
        event.preventDefault()
        event.stopPropagation()
      }
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    document.addEventListener('click', onClick, true)
    return () => {
      window.removeEventListener('beforeunload', onBeforeUnload)
      document.removeEventListener('click', onClick, true)
    }
  }, [dirty, location.hash])
}

import { useCallback, useEffect, useState } from 'react'
import { describeError, type ErrorDescription } from '../api'
import { beginRequest, endRequest } from '../progress'
import { subscribeRefresh } from '../refresh'

export interface AsyncState<T> {
  data: T | null
  error: ErrorDescription | null
  loading: boolean
  reload: () => void
}

export function useApi<T>(load: (() => Promise<T>) | null, deps: unknown[] = []): AsyncState<T> {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<ErrorDescription | null>(null)
  const [loading, setLoading] = useState(false)
  const [nonce, setNonce] = useState(0)

  const reload = useCallback(() => {
    setLoading(true)
    setNonce((value) => value + 1)
  }, [])

  useEffect(() => subscribeRefresh(reload), [reload])

  useEffect(() => {
    if (load === null) {
      setLoading(false)
      return
    }
    let cancelled = false
    setLoading(true)
    setError(null)
    beginRequest()
    load()
      .then((value) => {
        if (!cancelled) {
          setData(value)
        }
      })
      .catch((reason: unknown) => {
        if (!cancelled) {
          setError(describeError(reason))
        }
      })
      .finally(() => {
        endRequest()
        if (!cancelled) {
          setLoading(false)
        }
      })
    return () => {
      cancelled = true
    }
    // The caller owns the dependency list.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, nonce])

  return { data, error, loading, reload }
}

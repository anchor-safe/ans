type Listener = () => void

const listeners = new Set<Listener>()

// invalidate tells every mounted useApi consumer that server state changed.
// It is called after a successful mutation so lists, counters and detail
// panels refresh without a browser reload.
export function invalidate(): void {
  for (const listener of Array.from(listeners)) {
    listener()
  }
}

export function subscribeRefresh(listener: Listener): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

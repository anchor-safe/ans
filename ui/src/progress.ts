import { useSyncExternalStore } from 'react'

let pending = 0
const listeners = new Set<() => void>()

function emit(): void {
  for (const listener of Array.from(listeners)) {
    listener()
  }
}

export function beginRequest(): void {
  pending += 1
  emit()
}

export function endRequest(): void {
  pending = Math.max(0, pending - 1)
  emit()
}

export function pendingRequests(): number {
  return pending
}

export function subscribeProgress(listener: () => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function usePendingRequests(): number {
  return useSyncExternalStore(subscribeProgress, pendingRequests, () => 0)
}

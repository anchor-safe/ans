import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, describeError } from '../api'
import { clearToken, isAuthenticated, setToken } from '../auth'
import { HarborBadge } from '../components/Brand'
import { ThemeToggle } from '../components/ThemeToggle'

export default function Password() {
  const navigate = useNavigate()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!isAuthenticated()) {
      navigate('/login', { replace: true })
    }
  }, [navigate])

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    if (next !== confirm) {
      setError('The new passwords do not match.')
      return
    }
    if (next.length < 12) {
      setError('Use at least 12 characters.')
      return
    }
    setBusy(true)
    try {
      const result = await api.changePassword(current, next)
      setToken(result.token)
      navigate('/projects', { replace: true })
    } catch (reason) {
      setError(describeError(reason).message)
    } finally {
      setBusy(false)
    }
  }

  async function logout() {
    try {
      await api.logout()
    } catch {
      // The token may already be invalid; clearing locally is enough.
    }
    clearToken()
    navigate('/login', { replace: true })
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center bg-canvas p-6">
      <ThemeToggle className="absolute right-4 top-4" />
      <form onSubmit={submit} className="w-full max-w-sm rounded-card border border-line bg-surface p-6 shadow-card">
        <HarborBadge className="h-12 w-12" />
        <h1 className="mt-4 text-xl font-semibold tracking-tight text-ink">Choose a new password</h1>
        <p className="mt-1 text-sm text-muted">Your temporary password must be changed before you can continue.</p>

        <label htmlFor="current-password" className="mt-4 block text-sm font-medium text-ink-soft">
          Temporary password
        </label>
        <input
          id="current-password"
          type="password"
          autoComplete="current-password"
          autoFocus
          value={current}
          onChange={(event) => setCurrent(event.target.value)}
          className="mt-1 w-full rounded-control border border-line-strong bg-surface-muted px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15"
          required
        />
        <label htmlFor="new-password" className="mt-3 block text-sm font-medium text-ink-soft">
          New password
        </label>
        <input
          id="new-password"
          type="password"
          autoComplete="new-password"
          value={next}
          onChange={(event) => setNext(event.target.value)}
          className="mt-1 w-full rounded-control border border-line-strong bg-surface-muted px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15"
          required
          minLength={12}
        />
        <label htmlFor="confirm-password" className="mt-3 block text-sm font-medium text-ink-soft">
          Confirm new password
        </label>
        <input
          id="confirm-password"
          type="password"
          autoComplete="new-password"
          value={confirm}
          onChange={(event) => setConfirm(event.target.value)}
          className="mt-1 w-full rounded-control border border-line-strong bg-surface-muted px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15"
          required
          minLength={12}
        />
        {error !== null && (
          <p role="alert" className="mt-2 text-sm text-danger">
            {error}
          </p>
        )}
        <button
          type="submit"
          disabled={busy}
          className="mt-4 w-full rounded-control bg-accent px-3 py-2 text-sm font-medium text-on-accent transition-colors hover:bg-accent-deep disabled:opacity-60"
        >
          {busy ? 'Saving…' : 'Set password'}
        </button>
        <button type="button" onClick={logout} className="mt-3 w-full text-xs text-muted underline-offset-2 hover:underline">
          Sign out
        </button>
      </form>
    </main>
  )
}

import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, describeError } from '../api'
import { isAuthenticated, setToken } from '../auth'
import { HarborBadge } from '../components/Brand'
import { ThemeToggle } from '../components/ThemeToggle'

export default function Login() {
  const navigate = useNavigate()
  const [token, setTokenValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (isAuthenticated()) {
      navigate('/projects', { replace: true })
    }
  }, [navigate])

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.me(token.trim())
      setToken(token)
      navigate('/projects', { replace: true })
    } catch (reason) {
      setError(describeError(reason).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center bg-canvas p-6">
      <ThemeToggle className="absolute right-4 top-4" />
      <form onSubmit={submit} className="w-full max-w-sm rounded-card border border-line bg-surface p-6 shadow-card">
        <HarborBadge className="h-12 w-12" />
        <h1 className="mt-4 text-xl font-semibold tracking-tight text-ink">Anchor Safe</h1>
        <p className="mt-1 text-sm text-muted">Paste a scoped access token to continue.</p>
        <label htmlFor="token" className="mt-4 block text-sm font-medium text-ink-soft">
          Access token
        </label>
        <input
          id="token"
          type="password"
          autoComplete="off"
          autoFocus
          value={token}
          onChange={(event) => setTokenValue(event.target.value)}
          className="mt-1 w-full rounded-control border border-line-strong bg-surface-muted px-3 py-2 text-sm text-ink placeholder:text-muted-2 focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15"
          required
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
          {busy ? 'Checking…' : 'Sign in'}
        </button>
        <p className="mt-4 text-xs text-muted-2">The token is kept for this browser session only.</p>
      </form>
    </main>
  )
}

import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, describeError } from '../api'
import { isAuthenticated, setToken } from '../auth'
import { HarborBadge } from '../components/Brand'
import { ThemeToggle } from '../components/ThemeToggle'

type Mode = 'token' | 'password'

export default function Login() {
  const navigate = useNavigate()
  const [mode, setMode] = useState<Mode>('token')
  const [passwordEnabled, setPasswordEnabled] = useState(false)
  const [token, setTokenValue] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (isAuthenticated()) {
      navigate('/projects', { replace: true })
    }
  }, [navigate])

  useEffect(() => {
    let active = true
    api
      .authMethods()
      .then((result) => {
        if (active && result.methods.includes('password')) {
          setPasswordEnabled(true)
        }
      })
      .catch(() => {
        // Token login always works; a failed discovery only hides the tab.
      })
    return () => {
      active = false
    }
  }, [])

  async function submitToken(event: FormEvent) {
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

  async function submitPassword(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const result = await api.login(username.trim(), password)
      setToken(result.token)
      navigate(result.must_change_password ? '/password' : '/projects', { replace: true })
    } catch (reason) {
      setError(describeError(reason).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center bg-canvas p-6">
      <ThemeToggle className="absolute right-4 top-4" />
      <div className="w-full max-w-sm rounded-card border border-line bg-surface p-6 shadow-card">
        <HarborBadge className="h-12 w-12" />
        <h1 className="mt-4 text-xl font-semibold tracking-tight text-ink">Anchor Safe</h1>
        <p className="mt-1 text-sm text-muted">
          {mode === 'token' ? 'Paste a scoped access token to continue.' : 'Sign in with your local account.'}
        </p>

        {passwordEnabled && (
          <div role="tablist" aria-label="Sign-in method" className="mt-4 grid grid-cols-2 gap-1 rounded-control bg-surface-muted p-1">
            <button
              type="button"
              role="tab"
              aria-selected={mode === 'token'}
              onClick={() => {
                setMode('token')
                setError(null)
              }}
              className={`rounded-control px-3 py-1.5 text-xs font-medium transition-colors ${
                mode === 'token' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'
              }`}
            >
              Token
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={mode === 'password'}
              onClick={() => {
                setMode('password')
                setError(null)
              }}
              className={`rounded-control px-3 py-1.5 text-xs font-medium transition-colors ${
                mode === 'password' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'
              }`}
            >
              Login
            </button>
          </div>
        )}

        {mode === 'token' ? (
          <form onSubmit={submitToken}>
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
        ) : (
          <form onSubmit={submitPassword}>
            <label htmlFor="username" className="mt-4 block text-sm font-medium text-ink-soft">
              Username
            </label>
            <input
              id="username"
              type="text"
              autoComplete="username"
              autoFocus
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              className="mt-1 w-full rounded-control border border-line-strong bg-surface-muted px-3 py-2 text-sm text-ink placeholder:text-muted-2 focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15"
              required
            />
            <label htmlFor="password" className="mt-3 block text-sm font-medium text-ink-soft">
              Password
            </label>
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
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
              {busy ? 'Signing in…' : 'Sign in'}
            </button>
            <p className="mt-4 text-xs text-muted-2">
              The session token is kept for this browser session only. Ask an admin if you need a reset.
            </p>
          </form>
        )}
      </div>
    </main>
  )
}

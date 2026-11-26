import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, describeError } from '../api'
import { isAuthenticated, setToken } from '../auth'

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
    <main className="flex min-h-screen items-center justify-center bg-slate-50 p-6">
      <form onSubmit={submit} className="w-full max-w-sm rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
        <h1 className="text-xl font-semibold text-slate-900">Anchor Safe</h1>
        <p className="mt-1 text-sm text-slate-600">Paste a scoped access token to continue.</p>
        <label htmlFor="token" className="mt-4 block text-sm font-medium text-slate-700">
          Access token
        </label>
        <input
          id="token"
          type="password"
          autoComplete="off"
          autoFocus
          value={token}
          onChange={(event) => setTokenValue(event.target.value)}
          className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm focus:border-slate-500"
          required
        />
        {error !== null && (
          <p role="alert" className="mt-2 text-sm text-red-600">
            {error}
          </p>
        )}
        <button
          type="submit"
          disabled={busy}
          className="mt-4 w-full rounded-md bg-slate-900 px-3 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-60"
        >
          {busy ? 'Checking…' : 'Sign in'}
        </button>
        <p className="mt-4 text-xs text-slate-500">The token is kept for this browser session only.</p>
      </form>
    </main>
  )
}

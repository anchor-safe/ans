const TOKEN_KEY = 'ans.token'

export function getToken(): string {
  try {
    return (sessionStorage.getItem(TOKEN_KEY) ?? '').trim()
  } catch {
    return ''
  }
}

export function setToken(token: string): void {
  try {
    sessionStorage.setItem(TOKEN_KEY, token.trim())
  } catch {
    // storage can be unavailable; the session then lives in memory only
    throw new Error('browser storage is unavailable')
  }
}

export function clearToken(): void {
  try {
    sessionStorage.removeItem(TOKEN_KEY)
  } catch {
    // ignore
  }
}

export function isAuthenticated(): boolean {
  return getToken() !== ''
}

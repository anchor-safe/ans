// appBasePath reads the runtime <base> injected by the Go UI handler. It is
// empty at the root and "/ans" for a /ans/ mount.
export function appBasePath(): string {
  const raw = document.querySelector('base')?.getAttribute('href') ?? '/'
  const url = new URL(raw, window.location.origin)
  const path = url.pathname.replace(/\/+$/, '')
  return path === '' || path === '/' ? '' : path
}

export function appBasename(): string {
  return appBasePath() || '/'
}

export function apiPath(path: string): string {
  return `${appBasePath()}${path}`
}

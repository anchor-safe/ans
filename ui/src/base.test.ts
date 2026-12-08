import { afterEach, describe, expect, it } from 'vitest'
import { apiPath, appBasePath, appBasename } from './base'

afterEach(() => {
  document.querySelector('base')?.remove()
})

describe('appBasePath', () => {
  it('is empty without a base tag', () => {
    expect(appBasePath()).toBe('')
    expect(appBasename()).toBe('/')
    expect(apiPath('/v1/projects')).toBe('/v1/projects')
  })

  it('uses the injected base path', () => {
    const base = document.createElement('base')
    base.href = '/ans/'
    document.head.appendChild(base)
    expect(appBasePath()).toBe('/ans')
    expect(appBasename()).toBe('/ans')
    expect(apiPath('/v1/projects')).toBe('/ans/v1/projects')
  })
})

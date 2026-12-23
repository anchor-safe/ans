import { act, createElement, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useSlugDraft } from '../hooks/useSlugDraft'
import SlugFields from './SlugFields'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
  setter?.call(input, value)
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

function Harness() {
  const draft = useSlugDraft('secret')
  const [serverSuggestion, setServerSuggestion] = useState<string | null>(null)
  return createElement(SlugFields, {
    kind: 'secret',
    idPrefix: 'secret',
    displayName: draft.displayName,
    slug: draft.slug,
    onDisplayNameChange: draft.setDisplayName,
    onSlugChange: draft.setSlug,
    onApplySuggestion: (value: string) => {
      setServerSuggestion(null)
      draft.applySlug(value)
    },
    taken: ['baza-dannykh', 'baza-dannykh-2'],
    serverSuggestion,
  })
}

describe('SlugFields', () => {
  let root: ReturnType<typeof createRoot> | null = null

  beforeEach(() => {
    document.body.innerHTML = ''
    const container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
  })

  afterEach(async () => {
    await act(async () => {
      root?.unmount()
    })
    root = null
  })

  it('auto-generates a slug from a free-form name and suggests a free suffix on conflict', async () => {
    await act(async () => {
      root?.render(createElement(Harness))
    })
    const name = document.querySelector<HTMLInputElement>('#secret-name')
    const slug = document.querySelector<HTMLInputElement>('#secret-slug')
    if (name === null || slug === null) {
      throw new Error('fields not found')
    }
    await act(async () => {
      setInputValue(name, 'База данных')
    })
    expect(slug.value).toBe('baza-dannykh')
    expect(document.body.textContent).toContain('already taken')
    const suggestion = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find((item) =>
      item.textContent?.includes('Use baza-dannykh-3'),
    )
    if (suggestion === undefined) {
      throw new Error('suggestion button not found')
    }
    await act(async () => {
      suggestion.click()
    })
    expect(slug.value).toBe('baza-dannykh-3')
    expect(document.body.textContent).not.toContain('already taken')

    await act(async () => {
      setInputValue(slug, 'manual_slug')
    })
    await act(async () => {
      setInputValue(name, 'Другое имя')
    })
    expect(slug.value).toBe('manual_slug')
  })
})

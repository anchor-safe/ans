import { useState } from 'react'
import { slugify, type SlugKind } from '../slug'

export interface SlugDraftOptions {
  displayName?: string
  slug?: string
}

export function useSlugDraft(kind: SlugKind, initial?: SlugDraftOptions) {
  const [displayName, setDisplayNameValue] = useState(initial?.displayName ?? '')
  const [slug, setSlugValue] = useState(initial?.slug ?? slugify(initial?.displayName ?? '', kind))
  const [slugTouched, setSlugTouched] = useState(initial?.slug !== undefined && initial?.slug !== '')

  function setDisplayName(value: string) {
    setDisplayNameValue(value)
    if (!slugTouched) {
      setSlugValue(slugify(value, kind))
    }
  }

  function setSlug(value: string) {
    setSlugTouched(true)
    setSlugValue(value)
  }

  function applySlug(value: string) {
    setSlugTouched(true)
    setSlugValue(value)
  }

  function reset(next?: SlugDraftOptions) {
    setDisplayNameValue(next?.displayName ?? '')
    setSlugValue(next?.slug ?? slugify(next?.displayName ?? '', kind))
    setSlugTouched(next?.slug !== undefined && next?.slug !== '')
  }

  return { displayName, setDisplayName, slug, setSlug, applySlug, slugTouched, reset }
}

import { useMemo } from 'react'
import { isValidSlug, suggestSlug, type SlugKind } from '../slug'
import { Field, Input } from './ui'

export interface SlugFieldsProps {
  kind: SlugKind
  idPrefix: string
  displayName: string
  slug: string
  onDisplayNameChange: (value: string) => void
  onSlugChange: (value: string) => void
  onApplySuggestion: (value: string) => void
  taken: string[]
  disabled?: boolean
  serverSuggestion?: string | null
  namePlaceholder?: string
}

export default function SlugFields({
  kind,
  idPrefix,
  displayName,
  slug,
  onDisplayNameChange,
  onSlugChange,
  onApplySuggestion,
  taken,
  disabled = false,
  serverSuggestion = null,
  namePlaceholder,
}: SlugFieldsProps) {
  const takenSet = useMemo(() => new Set(taken), [taken])
  const nameError = displayName.trim() === '' ? 'Enter a name.' : null
  let slugError: string | null = null
  if (slug === '') {
    slugError = 'Slug is required.'
  } else if (!isValidSlug(slug, kind)) {
    slugError =
      kind === 'secret'
        ? 'Use lowercase letters, digits, dots, dashes or underscores; start with a letter or digit.'
        : 'Use lowercase letters, digits, dots or dashes; start with a letter or digit.'
  }
  const conflict = slugError === null && (takenSet.has(slug) || serverSuggestion !== null)
  const suggestion = conflict ? (serverSuggestion ?? suggestSlug(slug, takenSet, kind)) : null

  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <Field label="Name" htmlFor={`${idPrefix}-name`} hint="Display name: any language, spaces or punctuation.">
        <Input
          id={`${idPrefix}-name`}
          value={displayName}
          onChange={(event) => onDisplayNameChange(event.target.value)}
          placeholder={namePlaceholder ?? 'Database (production)'}
          autoComplete="off"
          disabled={disabled}
          aria-invalid={nameError !== null}
        />
        {nameError !== null && (
          <p role="alert" className="mt-1 text-2xs text-danger">
            {nameError}
          </p>
        )}
      </Field>
      <Field label="Slug" htmlFor={`${idPrefix}-slug`} hint="Used in URLs, CLI and <ans:...> references.">
        <Input
          id={`${idPrefix}-slug`}
          value={slug}
          onChange={(event) => onSlugChange(event.target.value.toLowerCase())}
          placeholder={kind === 'secret' ? 'database' : kind === 'env' ? 'prod' : 'payments'}
          autoComplete="off"
          spellCheck={false}
          disabled={disabled}
          aria-invalid={slugError !== null || conflict}
          className="font-mono text-xs"
        />
        {slugError !== null && (
          <p role="alert" className="mt-1 text-2xs text-danger">
            {slugError}
          </p>
        )}
        {conflict && suggestion !== null && (
          <p role="status" className="mt-1 text-2xs text-warn">
            Slug <span className="font-mono">{slug}</span> is already taken.{' '}
            <button
              type="button"
              className="font-medium underline underline-offset-2 transition-colors hover:text-ink"
              disabled={disabled}
              onClick={() => onApplySuggestion(suggestion)}
            >
              Use {suggestion}
            </button>
          </p>
        )}
      </Field>
    </div>
  )
}

import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type SecretSummary } from '../api'
import SecretMetadataDialog from './SecretMetadataDialog'

const testGlobal = globalThis as typeof globalThis & { IS_REACT_ACT_ENVIRONMENT?: boolean }
testGlobal.IS_REACT_ACT_ENVIRONMENT = true

const summary: SecretSummary = {
  revision: 2,
  updated_at: '2026-12-23T00:00:00Z',
  fields: ['password'],
  slug: 'database',
  display_name: 'База данных',
  description: 'Primary DB',
  owner: 'dba',
  tags: ['postgres'],
}

function setValue(element: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = element instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set
  setter?.call(element, value)
  element.dispatchEvent(new Event('input', { bubbles: true }))
}

function button(label: string): HTMLButtonElement {
  const found = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(
    (candidate) => candidate.textContent?.trim() === label,
  )
  if (found === undefined) {
    throw new Error(`button ${label} not found`)
  }
  return found
}

describe('SecretMetadataDialog', () => {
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
    vi.restoreAllMocks()
  })

  it('saves name, description, owner and tags', async () => {
    const update = vi.spyOn(api, 'updateSecretMetadata').mockResolvedValue({
      project: 'payments',
      env: 'prod',
      secret: 'database',
      slug: 'database',
      display_name: 'База (prod)',
      description: 'Updated',
      owner: 'sre',
      tags: ['pg', 'prod'],
    })
    const onSaved = vi.fn()
    const onClose = vi.fn()
    await act(async () => {
      root?.render(
        createElement(SecretMetadataDialog, {
          open: true,
          project: 'payments',
          env: 'prod',
          secret: 'database',
          summary,
          onSaved,
          onClose,
        }),
      )
    })
    const name = document.querySelector<HTMLInputElement>('#secret-metadata-name')
    const description = document.querySelector<HTMLTextAreaElement>('#secret-metadata-description')
    const owner = document.querySelector<HTMLInputElement>('#secret-metadata-owner')
    const tags = document.querySelector<HTMLInputElement>('#secret-metadata-tags')
    if (name === null || description === null || owner === null || tags === null) {
      throw new Error('metadata fields not found')
    }
    expect(name.value).toBe('База данных')
    await act(async () => {
      setValue(name, 'База (prod)')
      setValue(description, 'Updated')
      setValue(owner, 'sre')
      setValue(tags, 'pg, prod, pg')
    })
    await act(async () => {
      button('Save metadata').click()
    })
    expect(update).toHaveBeenCalledWith('payments', 'prod', 'database', {
      display_name: 'База (prod)',
      description: 'Updated',
      owner: 'sre',
      tags: ['pg', 'prod'],
    })
    expect(onSaved).toHaveBeenCalled()
    expect(onClose).toHaveBeenCalled()
  })
})

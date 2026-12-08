import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { HarborBadge, HarborMark } from './Brand'

describe('Harbor brand', () => {
  it('renders the badge with an accessible name and no external reference', () => {
    const html = renderToStaticMarkup(createElement(HarborBadge))
    expect(html).toContain('<svg')
    expect(html).toContain('<title>Anchor Safe</title>')
    expect(html).toContain('role="img"')
    expect(html).not.toContain('http')
  })

  it('renders the mark as decorative by default', () => {
    const html = renderToStaticMarkup(createElement(HarborMark))
    expect(html).toContain('aria-hidden="true"')
    expect(html).not.toContain('<title>')
    expect(html).not.toContain('http')
  })

  it('names the mark when a label is provided', () => {
    const html = renderToStaticMarkup(createElement(HarborMark, { label: 'Anchor Safe' }))
    expect(html).toContain('role="img"')
    expect(html).toContain('<title>Anchor Safe</title>')
  })
})

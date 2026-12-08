import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { JsonValueView } from './JsonValueView'

describe('JsonValueView', () => {
  it('renders a structured object as a tree', () => {
    const html = renderToStaticMarkup(createElement(JsonValueView, { text: '{"value":1,"nested":{"ok":true}}' }))
    expect(html).toContain('JSON')
    expect(html).toContain('value')
    expect(html).toContain('nested')
    expect(html).toContain('>1<')
    expect(html).toContain('Raw')
  })

  it('renders a non-JSON value as raw text', () => {
    const html = renderToStaticMarkup(createElement(JsonValueView, { text: 'plain text' }))
    expect(html).toContain('plain text')
    expect(html).not.toContain('JSON</span>')
  })

  it('treats array text as structured', () => {
    const html = renderToStaticMarkup(createElement(JsonValueView, { text: '[1,2,3]' }))
    expect(html).toContain('[3]')
    expect(html).toContain('Raw')
  })
})

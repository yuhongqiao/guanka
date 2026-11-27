import { describe, expect, it } from 'vitest'
import { safeHref } from './href'

describe('safeHref', () => {
  it('keeps http and https and drops every other scheme', () => {
    expect(safeHref('https://example.com/doc')).toBe('https://example.com/doc')
    expect(safeHref('HTTP://example.com/doc')).toBe('HTTP://example.com/doc')
    expect(safeHref('javascript:alert(1)')).toBe('')
    expect(safeHref('docs/1_需求/收银.md')).toBe('')
  })
})

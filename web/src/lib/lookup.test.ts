import { describe, expect, it } from 'vitest'
import { lookupPath } from './lookup'

describe('lookupPath', () => {
  it('opens a requirement, and a task on that requirement', () => {
    expect(lookupPath('shop', 'req-12')).toBe('/projects/shop/requirements/REQ-12')
    expect(lookupPath('shop', 'REQ-12/t3')).toBe('/projects/shop/requirements/REQ-12?task=T3')
  })

  it('leaves other codes for the server lookup', () => {
    expect(lookupPath('shop', 'BUG-3')).toBeNull()
    expect(lookupPath('', 'REQ-1')).toBeNull()
  })
})

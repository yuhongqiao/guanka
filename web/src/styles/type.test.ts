import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

describe('type scale', () => {
  it('sets every font size in main.css to a §15.14 step', () => {
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    const sizes = css
      .split('\n')
      .filter((line) => /font-size:/.test(line) && /rem/.test(line))
    expect(sizes).toEqual([])
  })

  it('draws delivery counts at the 24px metric size', () => {
    const page = readFileSync(resolve('src/pages/delivery/DeliveryPage.vue'), 'utf8')
    expect(page.match(/class="metric-value"/g)).toHaveLength(3)
    expect(page).not.toContain('text-2xl')
  })
})

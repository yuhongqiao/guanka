import { readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

function vueFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = resolve(dir, entry.name)
    if (entry.isDirectory()) return vueFiles(path)
    return entry.name.endsWith('.vue') ? [path] : []
  })
}

describe('markdown body', () => {
  it('uses one shared class everywhere markdown is rendered', () => {
    const tags: string[] = []
    for (const file of vueFiles(resolve('src'))) {
      const source = readFileSync(file, 'utf8')
      for (const tag of source.match(/<[^>]*\bv-html\b[^>]*>/g) ?? []) {
        if (tag.startsWith('<!--')) continue
        expect(tag, file).toContain('md-body')
        tags.push(tag)
      }
    }
    expect(tags.length).toBeGreaterThan(0)
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    expect(css).toContain('.md-body ul')
    expect(css).toContain('list-style: disc')
    expect(css).toContain('list-style: decimal')
    expect(css).toContain('.md-body th')
    expect(css).toContain('border: 1px solid var(--color-line)')
  })
})

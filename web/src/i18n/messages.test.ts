import { describe, expect, it } from 'vitest'
import type { LocaleMessages, MessageTree } from '@/i18n'
import { common } from './common'

const pages = import.meta.glob<{ default: LocaleMessages }>('../pages/*/i18n.ts', { eager: true })

function leafKeys(tree: MessageTree, prefix = ''): string[] {
  const keys: string[] = []
  for (const [key, value] of Object.entries(tree)) {
    const next = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') keys.push(next)
    else keys.push(...leafKeys(value, next))
  }
  keys.sort()
  return keys
}

describe('messages', () => {
  it('uses the same keys in Chinese and English', () => {
    expect(leafKeys(common.en)).toEqual(leafKeys(common['zh-CN']))
    for (const [path, module] of Object.entries(pages)) {
      const messages = module.default
      expect(leafKeys(messages.en), path).toEqual(leafKeys(messages['zh-CN']))
    }
  })

  it('uses Chinese quotation marks in Chinese messages', () => {
    const trees = [
      common['zh-CN'],
      ...Object.values(pages).map((module) => module.default['zh-CN']),
    ]
    function leaves(tree: MessageTree): string[] {
      const out: string[] = []
      for (const value of Object.values(tree)) {
        if (typeof value === 'string') out.push(value)
        else out.push(...leaves(value))
      }
      return out
    }
    for (const tree of trees) {
      for (const text of leaves(tree)) expect(text, text).not.toMatch(/["「」]/)
    }
  })

  it('does not let a page directory replace a shared message key', () => {
    const shared = new Set([...Object.keys(common['zh-CN']), ...Object.keys(common.en)])
    for (const path of Object.keys(pages)) {
      const dir = path.split('/').at(-2)
      expect(dir, path).toBeTruthy()
      expect(shared.has(dir ?? ''), `${dir} clashes with common.ts`).toBe(false)
    }
  })
})

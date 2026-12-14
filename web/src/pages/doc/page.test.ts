import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const doc = {
  id: '00000000-0000-0000-0000-000000000041',
  path: '方案/接口',
  title: '接口',
  body: '见 REQ-001',
  html: '<p>见 REQ-001</p>',
  rowVersion: 1,
  requirements: [{ code: 'REQ-001', name: '退货' }],
  updatedAt: '2026-11-28T00:00:00Z',
}

describe('doc page', () => {
  it('shows the sanitized html and the linked requirement', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/versions')) return json([])
      if (url.pathname.includes('/docs/')) return json(doc)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs/00000000-0000-0000-0000-000000000041')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).toContain('见 REQ-001'))
    expect(page.text()).toContain('REQ-001')
    expect(page.text()).toContain('退货')
    expect(page.html()).not.toContain('<script')
    expect(page.find('#ver-from').exists()).toBe(false)
  })

  it('compares the latest two actual versions and labels both results', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/versions'))
        return json([1, 2, 3].map((number) => ({ number, title: doc.title })))
      if (url.pathname.endsWith('/compare')) {
        expect(url.searchParams.get('from')).toBe('2')
        expect(url.searchParams.get('to')).toBe('3')
        return json({
          left: { number: 2, html: '<p>旧内容</p>' },
          right: { number: 3, html: '<p>新内容</p>' },
        })
      }
      if (url.pathname.includes('/docs/')) return json(doc)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs/' + doc.id)
    await vi.waitFor(() => expect(page.get('#ver-from').element).toHaveProperty('value', '2'))
    expect(page.get('#ver-to').element).toHaveProperty('value', '3')
    const compare = page
      .get('#ver-to')
      .element.parentElement!.parentElement!.querySelector('button')!
    compare.click()
    await vi.waitFor(() => expect(page.text()).toContain('旧内容'))
    expect(page.text()).toContain('新内容')
    await page.get('#ver-from').setValue('3')
    expect(compare.disabled).toBe(true)
    expect(page.text()).not.toContain('旧内容')
  })
})

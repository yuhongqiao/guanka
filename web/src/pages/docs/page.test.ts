import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

describe('docs page', () => {
  it('shows the empty copy and a document in its directory', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/docs')) {
        return json({
          items: [
            {
              id: '00000000-0000-0000-0000-000000000041',
              path: '方案/接口',
              title: '接口',
              updatedAt: '',
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/docs')
    await flushPromises()
    await vi.waitFor(() => expect(page.text()).toContain('接口'))
    expect(page.text()).toContain('方案')
  })
})

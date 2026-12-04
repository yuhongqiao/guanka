import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  status: 'active',
  myRole: 'manager',
}

const pending = {
  id: '00000000-0000-0000-0000-000000000031',
  version: 'v1.0',
  phase: 'requirement',
  status: 'pending',
  applicantName: '林夏',
  applicantKind: 'human',
  ownerName: '',
  createdAt: '2026-11-30T00:00:00Z',
  allowedActions: [],
  items: [],
  approvers: [],
  criteria: [],
}

const passed = {
  ...pending,
  id: '00000000-0000-0000-0000-000000000032',
  version: 'v0.9',
  status: 'passed',
  applicantName: '严川',
  createdAt: '2026-11-01T00:00:00Z',
}

describe('reviews page', () => {
  it('filters pending reviews from the address', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/reviews')) {
        const status = url.searchParams.get('status')
        const items = [pending, passed].filter((item) => !status || item.status === status)
        return json({ items, total: items.length })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/reviews')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v0.9'))
    expect(wrapper.text()).toContain('v1.0')
    const tab = wrapper.findAll('button').find((button) => button.text() === '待审')
    await tab?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).not.toContain('v0.9'))
    expect(wrapper.text()).toContain('v1.0')
    const requested = vi.mocked(fetch).mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      return url.includes('status=pending')
    })
    expect(requested).toBe(true)
    wrapper.unmount()
  })

  it('asks the server for reviews waiting for me', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/reviews')) return json({ items: [pending], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/reviews')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v1.0'))
    const tab = wrapper.findAll('button').find((button) => button.text() === '只看待我验收')
    expect(tab).toBeTruthy()
    await tab!.trigger('click')
    await flushPromises()
    await vi.waitFor(() => {
      const requested = vi.mocked(fetch).mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return url.includes('mine=true')
      })
      expect(requested).toBe(true)
    })
    wrapper.unmount()
  })
})

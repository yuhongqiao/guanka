import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: '1', code: 'shop', name: '门店收银', myRole: 'manager' }

describe('shell', () => {
  it('shows the menu, hides organization for a non-admin, and jumps to a requirement code', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json({ ...me, isAdmin: false })
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('地盘'))
    expect(wrapper.text()).toContain('项目总览')
    expect(wrapper.text()).toContain('看板')
    expect(wrapper.text()).not.toContain('组织')
    expect(wrapper.find('[aria-label="通知"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="通知"]').text()).not.toMatch(/\d/)

    await wrapper.get('[data-testid="lookup"]').setValue('BUG-3')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('没有找到这个编号')
  })

  it('shows organization and admin for a system administrator', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('组织'))
    expect(wrapper.text()).toContain('后台')
    expect(wrapper.text()).toContain('还没有内容')
  })
})

import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: '1', code: 'shop', name: '门店收银', myRole: 'manager' }

describe('shell', () => {
  it('shows the menu, hides organization for a non-admin, and jumps to a requirement code', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json({ ...me, isAdmin: false })
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname.endsWith('/lookup')) {
        const code = url.searchParams.get('code')
        if (code === 'BUG-3') {
          return json({
            kind: 'bug',
            code: 'BUG-3',
            path: '/projects/shop/bugs/BUG-3',
          })
        }
        return json({ error: { code: 'NOT_FOUND', message: 'not found' } }, 404)
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('工作台'))
    expect(wrapper.text()).toContain('项目')
    expect(wrapper.text()).toContain('看板')
    expect(wrapper.text()).not.toContain('接入')
    expect(wrapper.text()).not.toContain('组织')
    expect(wrapper.find('a[href="/notifications"]').exists()).toBe(false)
    expect(wrapper.find('[aria-label="通知"]').exists()).toBe(false)

    await wrapper.get('[data-testid="lookup"]').setValue('nope')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('没有找到这个编号')
    await wrapper.get('[data-testid="lookup"]').setValue('BUG-3')
    await wrapper.get('form').trigger('submit')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="shell-path"]').text()).toContain(
        '/projects/shop/bugs/BUG-3',
      ),
    )
    expect(wrapper.get('[data-testid="shell-path"]').attributes('aria-hidden')).toBe('true')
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
    expect(wrapper.text()).toContain('系统设置')
    expect(wrapper.text()).toContain('系统信息')
    expect(wrapper.text()).toContain('手上没有待办')
    const org = wrapper.findAll('button').find((item) => item.text() === '组织')
    await org?.trigger('click')
    expect(wrapper.text()).not.toContain('用户')
    await org?.trigger('click')
    expect(wrapper.text()).toContain('用户')
    await wrapper.get('[data-testid="lookup"]').setValue('REQ-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('先选择一个项目')
  })

  it('shows the organization pages to a manager and hides the admin link', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') {
        return json({ ...me, isAdmin: false, globalRole: 'manager' })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('组织'))
    expect(wrapper.text()).toContain('用户')
    expect(wrapper.text()).toContain('部门')
    expect(wrapper.text()).toContain('全公司动态')
    expect(wrapper.text()).not.toContain('后台')
  })
})

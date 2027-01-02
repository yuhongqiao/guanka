import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: '1', code: 'shop', name: '门店收银', myRole: 'manager' }

afterEach(() => {
  localStorage.clear()
  i18n.global.locale.value = 'zh-CN'
})

describe('shell', () => {
  it('keeps the project tools when opening the workbench instead of a separate tasks menu', async () => {
    const items = [project, { ...project, id: '2', code: 'cafe', name: '咖啡店' }]
    const requests: (string | null)[] = []
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items })
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'active' })
      if (url.pathname === '/api/my') {
        requests.push(url.searchParams.get('project'))
        return json({ projects: items, groups: [], activity: [] })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/bugs?priority=3')
    const home = () => wrapper.get('.side-nav a[aria-label="工作台"]')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="project-switch"]').text()).toBe(project.name),
    )
    expect(wrapper.find('.side-nav a[href="/projects/shop/tasks"]').exists()).toBe(false)
    expect(home().attributes('href')).toBe('/my?project=shop')
    expect(wrapper.get('a.brand').attributes('href')).toBe('/my?project=shop')
    await home().trigger('click')
    await vi.waitFor(() => expect(requests).toEqual(['shop']))
    expect(home().classes()).toContain('side-link-on')
    expect(wrapper.get('[data-testid="project-switch"]').text()).toBe(project.name)
    expect(wrapper.find('.side-nav a[href="/projects/shop/requirements"]').exists()).toBe(true)
    await wrapper.get('[data-testid="new-item"]').trigger('click')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-kind="bug"]').attributes('href')).toBe(
        '/projects/shop/bugs?create=bug',
      ),
    )
    wrapper.unmount()
  })

  it('opens the only available project menu on the personal landing page', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project] })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="project-switch"]').text()).toBe(project.name),
    )
    expect(wrapper.find('.side-nav a[href="/projects/shop/bugs"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it.each([
    ['manager', 'active', 5],
    ['business', 'active', 1],
    ['guest', 'active', 0],
    ['developer', 'paused', 0],
    ['tester', 'closed', 0],
  ] as const)('limits quick entry for %s in %s projects', async (myRole, status, count) => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole, status })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.find('h1').exists()).toBe(true))
    await flushPromises()
    const open = wrapper.find('[data-testid="new-item"]')
    expect(open.exists()).toBe(count > 0)
    expect(wrapper.findAll('[data-kind]')).toHaveLength(0)
    if (count) {
      await open.trigger('click')
      await vi.waitFor(() => expect(wrapper.findAll('[data-kind]')).toHaveLength(count))
      expect(wrapper.get('[data-kind="bug"]').text()).toContain('缺陷')
    }
    wrapper.unmount()
  })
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
    await vi.waitFor(() => expect(wrapper.find('[aria-label="通知"]').exists()).toBe(true))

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

  it('explains a missing project and still retries a server error', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') {
        return json({ error: { code: 'NOT_FOUND', message: 'missing' } }, 404)
      }
      return json({ items: [], total: 0 })
    })
    const missing = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(missing.get('[data-testid="project-missing"]').text()).toContain(
        '没有这个项目，或你不是它的成员。',
      ),
    )
    const card = missing.get('[data-testid="project-missing"]')
    expect(card.classes()).toContain('empty-next')
    expect(card.get('p').classes()).toContain('font-medium')
    const back = card.get('a.go-person')
    expect(back.attributes('href')).toBe('/projects')
    expect(back.text()).toContain('回到项目列表')
    expect(missing.find('a[href="/projects/shop/requirements"]').exists()).toBe(false)
    expect(missing.text()).not.toContain('重试')
    expect(missing.text()).toContain('选择项目')
    missing.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/board')) {
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(failed.text()).toContain('重试'))
    expect(failed.find('[data-testid="project-missing"]').exists()).toBe(false)
    expect(failed.find('a[href="/projects/shop/requirements"]').exists()).toBe(true)
    expect(failed.find('a[href="/projects/shop/backlog"]').exists()).toBe(false)
    failed.unmount()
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

  it('collapses the menu to icons and keeps a menu button for a narrow screen', async () => {
    localStorage.removeItem('guanka.nav')
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop')
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('工作台'))
      expect(wrapper.get('[aria-label="打开菜单"]').attributes('aria-expanded')).toBe('false')
      await wrapper.get('[aria-label="收起菜单"]').trigger('click')
      expect(wrapper.get('.app-grid').attributes('data-collapsed')).toBe('true')
      expect(wrapper.text()).not.toContain('工作台')
      expect(localStorage.getItem('guanka.nav')).toBe('icons')
    } finally {
      wrapper.unmount()
      localStorage.removeItem('guanka.nav')
    }
  })

  it('exposes the account menu as a button', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/my')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Ada'))
    const menus = wrapper.findAll('header summary')
    expect(menus).toHaveLength(4)
    for (const menu of menus) expect(menu.attributes('role')).toBe('button')
    expect(wrapper.get('[data-testid="project-switch"]').attributes('role')).toBe('button')
    expect(wrapper.get('header summary[aria-label="帮助"]').attributes('role')).toBe('button')
    const account = menus.find((item) => item.text().includes('Ada'))
    expect(account?.attributes('role')).toBe('button')
    expect(account?.text()).toContain('Ada')
  })

  it('uses the system name in the top bar and points help at the manual', async () => {
    const options = (systemName: string) =>
      json({ allowSignup: false, oidcEnabled: false, oidcButtonText: '', systemName })
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/auth/options') return options('南栈')
      return json({ items: [], total: 0 })
    })
    const named = await mountApp('/my')
    await vi.waitFor(() => expect(named.get('a.brand').text()).toContain('南栈'))
    expect(named.get('a.brand').text().trim()).toBe('南栈')
    expect(named.get('a.brand svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(document.title).toBe('南栈')
    expect(named.text()).toContain(
      '使用手册随源码发布，在 docs/6_上线/使用手册.md。先从项目页建一个项目，再打开看板。',
    )
    expect(named.text()).not.toContain('关卡')
    named.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/auth/options') return options('')
      return json({ items: [], total: 0 })
    })
    const plain = await mountApp('/my')
    await vi.waitFor(() => expect(plain.get('a.brand').text()).toContain('关卡'))
    expect(plain.get('a.brand').text().trim()).toBe('关卡')
    expect(plain.get('a.brand svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(document.title).toBe('关卡')
    plain.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/my')
    await vi.waitFor(() => expect(english.get('a.brand').text()).toContain('Guanka'))
    expect(english.get('a.brand').text().trim()).toBe('Guanka')
    expect(english.get('a.brand svg.brand-mark').attributes('aria-hidden')).toBe('true')
    expect(document.title).toBe('Guanka')
    expect(english.text()).toContain(
      'The manual ships with the source, at docs/6_上线/使用手册.md. Create a project from the projects page, then open the board.',
    )
    english.unmount()
  })
})

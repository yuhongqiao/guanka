import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { confirmButton, json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const item = {
  id: '00000000-0000-0000-0000-000000000070',
  name: '收款接口',
  party: '北境银行',
  contact: '钱程',
  kind: 'payment',
  status: 'integrating',
  needed: '测试商户号和报文样例',
  progress: '报文样例已到',
  requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
  credentials: [{ id: '00000000-0000-0000-0000-000000000081', name: '测试商户' }],
  rowVersion: 2,
  allowedActions: ['edit', 'complete', 'skip'],
  ownerName: '林夏',
  agreedOn: '2000-01-01',
  overdue: true,
  overdueDays: 4,
  updatedAt: '2026-11-30T00:00:00Z',
  createdAt: '2026-11-30T00:00:00Z',
}

function page(url: URL, init: RequestInit | undefined) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/comments')) {
    if (init?.method === 'POST') return json({ id: 'c1', body: '联调记录', authorName: '林夏' })
    return json({ items: [], total: 0 })
  }
  if (url.pathname.includes('/dependencies/')) {
    if (init?.method === 'PATCH') return json({ ...item, status: 'done', verifyNote: '收款成功' })
    return json(item)
  }
  if (url.pathname.endsWith('/blockers') && init?.method === 'POST') {
    return json({ id: 'b1', summary: '等账号', requirements: ['REQ-001'], status: 'open' })
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('guanka.locale')
  i18n.global.locale.value = 'zh-CN'
})

describe('dependency page', () => {
  it('shows the materials, a credential name, and marks the dependency done', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if ((init?.method === 'PATCH' || init?.method === 'POST') && typeof init.body === 'string') {
        bodies.push(init.body)
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('测试商户号和报文样例'))
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="comments-empty"]').text()).toBe('还没有联调记录。'),
    )
    expect(wrapper.text()).toContain('报文样例已到')
    expect(wrapper.text()).toContain('测试商户')
    expect(wrapper.text()).toContain('逾期 4 天')
    expect(wrapper.find('[data-testid="dep-received"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="dep-done"]').classes()).toContain('bg-primary')
    expect(wrapper.get('[data-testid="dep-overdue"]').classes()).toContain('text-danger')
    expect(wrapper.text()).not.toContain('显示')
    const edit = wrapper.findAll('button').find((button) => button.text().trim() === '编辑外部依赖')
    await edit?.trigger('click')
    await wrapper.get('[data-testid="dep-agreed"]').setValue('2026-12-01')
    await wrapper.get('[data-testid="dep-edit-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('2026-12-01'))).toBe(true))
    await wrapper.get('[data-testid="dep-done"]').trigger('click')
    await wrapper.get('[data-testid="dep-verify"]').setValue('测试商户号收款成功')
    await wrapper
      .get('[data-testid="dep-verify"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('verifyNote'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('verifyNote')) ?? '{}') as Record<
      string,
      unknown
    >
    expect(sent.status).toBe('done')
    expect(sent.rowVersion).toBe(2)

    expect(
      wrapper.get('[data-testid="dep-comment"]').element.closest('form')?.querySelector('button')
        ?.textContent,
    ).toContain('发送')
    await wrapper.get('[data-testid="dep-comment"]').setValue('联调记录：报文对过了')
    await wrapper
      .get('[data-testid="dep-comment"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(
        bodies.some((body) => body.includes('dependency:00000000-0000-0000-0000-000000000070')),
      ).toBe(true),
    )
    wrapper.unmount()
  })

  it('says there are no comments on a closed project and hides the box', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, init)
    })
    const closed = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() =>
      expect(closed.get('[data-testid="comments-empty"]').text()).toBe('还没有联调记录。'),
    )
    expect(closed.find('[data-testid="dep-comment"]').exists()).toBe(false)
    expect(closed.findAll('button').some((button) => button.text() === '发送')).toBe(false)
    i18n.global.locale.value = 'en'
    await vi.waitFor(() =>
      expect(closed.get('[data-testid="comments-empty"]').text()).toBe('No integration notes yet.'),
    )
    expect(closed.text()).toContain('Integration notes')
    i18n.global.locale.value = 'zh-CN'
    await flushPromises()
    localStorage.removeItem('guanka.locale')
    closed.unmount()
  })

  it('lists linked blockers and asks before clearing them', async () => {
    const clears: string[] = []
    const blocker = {
      id: 'b1',
      summary: '等银行测试账号',
      status: 'open',
      requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
    }
    const arrived = { ...item, status: 'received', blockers: [blocker] }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/clear')) {
        clears.push(url.pathname)
        return json({ id: 'b1', status: 'cleared' })
      }
      if (url.pathname.includes('/dependencies/') && init?.method === 'PATCH') return json(arrived)
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, status: 'waiting', blockers: [blocker] })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="dep-blockers"]').text()).toContain('等银行测试账号'),
    )
    const blockerRow = wrapper.get('[data-testid="dep-blocker-row"]')
    expect(blockerRow.get('[data-testid="blocker-summary"]').text()).toBe('等银行测试账号')
    expect(blockerRow.get('[data-testid="blocker-status"]').text()).toBe('未解除')
    const link = blockerRow.get('a')
    expect(link.text()).toContain('REQ-001')
    expect(link.text()).toContain('银行卡收款')
    expect(link.attributes('href')).toBe('/projects/shop/requirements/REQ-001')
    expect(blockerRow.get('button').text()).toBe('解除')
    const edit = wrapper.findAll('button').find((button) => button.text().trim() === '编辑外部依赖')
    await edit?.trigger('click')
    expect(wrapper.get('[data-testid="dep-owner"]').text()).toContain('不指定')
    expect(wrapper.get('[data-testid="dep-owner"]').text()).not.toContain('全部')
    await wrapper.get('[data-testid="dep-status"]').setValue('received')
    await wrapper.get('[data-testid="dep-edit-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('一起解除阻塞“等银行测试账号”？'))
    expect(wrapper.get('[data-testid="dep-clear-prompt"]').text()).toBe(
      '解除后，被它挡住的需求回到原来的状态：REQ-001。',
    )
    await wrapper.get('[data-testid="dep-clear-later"]').trigger('click')
    await flushPromises()
    expect(clears).toEqual([])
    expect(wrapper.text()).not.toContain('要一起解除吗？')

    const again = wrapper
      .findAll('button')
      .find((button) => button.text().trim() === '编辑外部依赖')
    await again?.trigger('click')
    await wrapper.get('[data-testid="dep-status"]').setValue('received')
    await wrapper.get('[data-testid="dep-edit-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => wrapper.get('[data-testid="dep-clear-together"]'))
    await wrapper.get('[data-testid="dep-clear-together"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(clears.some((path) => path.endsWith('/blockers/b1/clear'))).toBe(true),
    )
    wrapper.unmount()
  })

  it('clears one linked blocker from its row', async () => {
    const clears: string[] = []
    const blocker = {
      id: 'b1',
      summary: '等银行测试账号',
      status: 'open',
      requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/clear')) {
        clears.push(url.pathname)
        return json({ id: 'b1', status: 'cleared' })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, status: 'waiting', blockers: [blocker] })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => wrapper.get('[data-testid="dep-blocker-row"]'))
    await wrapper.get('[data-testid="dep-blocker-row"] button').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(clears.some((path) => path.endsWith('/blockers/b1/clear'))).toBe(true),
    )
    wrapper.unmount()
  })

  it('marks materials received from the header when nothing is blocked', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.includes('/dependencies/') && init?.method === 'PATCH') {
        if (typeof init.body === 'string') bodies.push(init.body)
        return json({ ...item, status: 'received', blockers: [] })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, status: 'waiting', blockers: [] })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => wrapper.get('[data-testid="dep-received"]'))
    expect(wrapper.get('[data-testid="dep-received"]').classes()).toContain('bg-primary')
    expect(wrapper.get('[data-testid="dep-done"]').classes()).not.toContain('bg-primary')
    await wrapper.get('[data-testid="dep-received"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.length).toBeGreaterThan(0))
    const sent = JSON.parse(bodies[0] ?? '{}') as { status?: string; rowVersion?: number }
    expect(sent.status).toBe('received')
    expect(sent.rowVersion).toBe(2)
    expect(Object.keys(sent)).toEqual(['status', 'rowVersion'])
    expect(wrapper.text()).not.toContain('要一起解除吗')
    wrapper.unmount()
  })

  it('asks to clear linked blockers when materials are marked received', async () => {
    const clears: string[] = []
    const blocker = {
      id: 'b1',
      summary: '等银行测试账号',
      status: 'open',
      requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/clear')) {
        clears.push(url.pathname)
        return json({ id: 'b1', status: 'cleared' })
      }
      if (url.pathname.includes('/dependencies/') && init?.method === 'PATCH') {
        return json({ ...item, status: 'received', blockers: [blocker] })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, status: 'waiting', blockers: [blocker] })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => wrapper.get('[data-testid="dep-received"]'))
    await wrapper.get('[data-testid="dep-received"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('一起解除阻塞“等银行测试账号”？'))
    expect(wrapper.get('[data-testid="dep-clear-prompt"]').text()).toBe(
      '解除后，被它挡住的需求回到原来的状态：REQ-001。',
    )
    await wrapper.get('[data-testid="dep-clear-later"]').trigger('click')
    await flushPromises()
    expect(clears).toEqual([])

    await wrapper.get('[data-testid="dep-received"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => wrapper.get('[data-testid="dep-clear-together"]'))
    await wrapper.get('[data-testid="dep-clear-together"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(clears.some((path) => path.endsWith('/blockers/b1/clear'))).toBe(true),
    )
    wrapper.unmount()
  })

  it('says what clearing does when the blocker names no requirements', async () => {
    const blocker = {
      id: 'b1',
      summary: '等银行测试账号',
      status: 'open',
      requirements: [] as { code: string; name: string }[],
    }
    stubFetch((url, init) => {
      if (url.pathname.includes('/dependencies/') && init?.method === 'PATCH') {
        return json({ ...item, status: 'received', blockers: [blocker] })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, status: 'waiting', blockers: [blocker] })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => wrapper.get('[data-testid="dep-received"]'))
    await wrapper.get('[data-testid="dep-received"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('一起解除阻塞“等银行测试账号”？'))
    expect(wrapper.get('[data-testid="dep-clear-prompt"]').text()).toBe(
      '解除后，被它挡住的需求回到原来的状态。',
    )
    wrapper.unmount()
  })

  it('shows a dependency secret only after confirm', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/reveal')) {
        return json({
          name: '测试商户',
          kind: 'password',
          storage: 'text',
          secret: 'north-test-password',
        })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({
          ...item,
          credentials: [{ ...item.credentials[0], allowedActions: ['reveal'] }],
        })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => expect(wrapper.get('[data-testid="dep-reveal"]').text()).toBe('显示'))
    expect(wrapper.text()).not.toContain('north-test-password')
    await wrapper.get('[data-testid="dep-reveal"]').trigger('click')
    await vi.waitFor(() => expect(document.body.textContent).toContain('会留下查看记录。'))
    expect(wrapper.text()).not.toContain('north-test-password')
    await confirmButton('confirm-cancel').trigger('click')
    await wrapper.get('[data-testid="dep-reveal"]').trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="dep-secret"]').text()).toContain('north-test-password'),
    )
    wrapper.unmount()
  })

  it('lets a manager create, list, reveal, and grant a dependency secret', async () => {
    const person = {
      id: '00000000-0000-0000-0000-0000000000d1',
      kind: 'human',
      userId: '00000000-0000-0000-0000-0000000000d1',
      name: '林夏',
      role: 'developer',
      status: 'active',
    }
    const secret = {
      id: '00000000-0000-0000-0000-000000000081',
      name: '测试商户',
      kind: 'password',
      purpose: 'test',
      allowedActions: ['reveal', 'grant'],
      grants: [],
    }
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (typeof init?.body === 'string') bodies.push(init.body)
      if (url.pathname.endsWith('/members')) return json({ items: [person], total: 1 })
      if (url.pathname.endsWith('/reveal')) {
        return json({
          name: '测试商户',
          kind: 'password',
          storage: 'text',
          secret: 'north-test-password',
        })
      }
      if (url.pathname.endsWith('/credentials') && init?.method === 'POST') {
        return json({ ...secret, name: '银行证书' })
      }
      if (url.pathname.includes('/dependencies/')) {
        return json({
          ...item,
          allowedActions: ['edit', 'credential'],
          credentials: [secret],
        })
      }
      return page(url, init)
    })
    const wrapper = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="dep-credential"]').text()).toBe('新建机密信息'),
    )
    expect(wrapper.text()).toContain('测试商户')
    await wrapper.get('[data-testid="dep-reveal"]').trigger('click')
    await confirmButton('confirm-action').trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="dep-secret"]').text()).toContain('north-test-password'),
    )
    await wrapper.get('[data-testid="dep-grant"]').trigger('click')
    await wrapper.get(`[data-testid="grant-${person.userId}"]`).setValue(true)
    await wrapper.get('[data-testid="grant-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes(person.userId))).toBe(true))
    await wrapper.get('[data-testid="dep-credential"]').trigger('click')
    await wrapper.get('[data-testid="cred-name"]').setValue('银行证书')
    await wrapper.get('[data-testid="cred-secret"]').setValue('bank-test-password')
    await wrapper.get('[data-testid="cred-form"]').trigger('submit')
    await flushPromises()
    const created = JSON.parse(bodies.find((body) => body.includes('银行证书')) ?? '{}') as {
      dependencyId?: string
      secret?: string
    }
    expect(created.dependencyId).toBe(item.id)
    expect(created.secret).toBe('bank-test-password')
    wrapper.unmount()

    stubFetch((url, init) => {
      if (url.pathname.includes('/dependencies/')) {
        return json({ ...item, allowedActions: ['edit'], credentials: [secret] })
      }
      return page(url, init)
    })
    const reader = await mountApp(
      '/projects/shop/dependencies/00000000-0000-0000-0000-000000000070',
    )
    await vi.waitFor(() => expect(reader.text()).toContain('测试商户'))
    expect(reader.find('[data-testid="dep-credential"]').exists()).toBe(false)
    expect(reader.find('[data-testid="dep-reveal"]').exists()).toBe(true)
    reader.unmount()
  })
})

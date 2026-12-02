import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const requirement = { id: 'r1', code: 'REQ-001', name: '银行卡收款' }
const item = {
  id: '00000000-0000-0000-0000-000000000070',
  name: '收款接口',
  party: '北境银行',
  contact: '钱程',
  kind: 'payment',
  status: 'waiting',
  needed: '测试商户号',
  progress: '',
  requirements: [{ code: 'REQ-001', name: '银行卡收款' }],
  credentials: [],
  rowVersion: 1,
  allowedActions: ['edit', 'complete', 'skip'],
  ownerName: '林夏',
  agreedOn: '2000-01-01',
  overdue: true,
  overdueDays: 12,
  updatedAt: '2026-11-30T00:00:00Z',
  createdAt: '2026-11-30T00:00:00Z',
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements')) return json({ items: [requirement], total: 1 })
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/dependencies')) {
    if (init?.method === 'POST') return json(item)
    return json({ items: mode === 'data' ? [item] : [], total: mode === 'data' ? 1 : 0 })
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('dependencies page', () => {
  it('shows an empty list and creates one dependency', async () => {
    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/dependencies')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有外部依赖'))
    empty.unmount()

    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST' && typeof init.body === 'string') bodies.push(init.body)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/dependencies')
    await vi.waitFor(() => expect(wrapper.text()).toContain('收款接口'))
    expect(wrapper.text()).toContain('北境银行')
    expect(wrapper.text()).toContain('测试商户号')
    expect(wrapper.text()).toContain('REQ-001')
    expect(wrapper.text()).toContain('逾期 12 天')
    expect(wrapper.get('[data-testid="dep-overdue"]').classes()).toContain('text-danger')
    await wrapper.get('[data-testid="dep-create"]').trigger('click')
    await wrapper.get('[data-testid="dep-name"]').setValue('发票接口')
    await wrapper.get('[data-testid="dep-party"]').setValue('北境银行')
    await wrapper.get('[data-testid="dep-agreed"]').setValue('2026-12-31')
    await wrapper.get('[data-testid="dep-form"]').trigger('submit')
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('发票接口'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('发票接口')) ?? '{}') as Record<
      string,
      unknown
    >
    expect(sent.party).toBe('北境银行')
    expect(sent.kind).toBe('payment')
    expect(sent.agreedOn).toBe('2026-12-31')
    expect(sent).not.toHaveProperty('status')
    wrapper.unmount()
  })

  it('marks a missing date and owner, and leaves a finished dependency unmarked', async () => {
    const waiting = {
      ...item,
      id: '00000000-0000-0000-0000-000000000071',
      name: '缺项',
      agreedOn: '',
      ownerName: '',
      overdue: false,
    }
    const done = {
      ...item,
      id: '00000000-0000-0000-0000-000000000072',
      name: '已完',
      status: 'done',
      agreedOn: '',
      ownerName: '',
      overdue: false,
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/dependencies') && init?.method !== 'POST') {
        return json({ items: [waiting, done], total: 2 })
      }
      return page(url, init, 'empty')
    })
    const wrapper = await mountApp('/projects/shop/dependencies')
    await vi.waitFor(() => expect(wrapper.text()).toContain('缺项'))
    expect(wrapper.text().match(/未约定/g)).toEqual(['未约定'])
    expect(wrapper.text().match(/未指定/g)).toEqual(['未指定'])
    expect(wrapper.get('.text-warning').classes()).toContain('text-warning')
    const labels = wrapper.findAll('.status')
    expect(labels[0]?.text()).toContain('等资料')
    expect(labels[1]?.text()).toContain('已完成')
    expect(labels[0]?.classes()).toContain('status')
    wrapper.unmount()
  })
})

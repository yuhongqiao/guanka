import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const requirement = {
  id: '00000000-0000-0000-0000-000000000011',
  code: 'REQ-001',
  name: '退货',
  priority: 'medium',
  docPath: 'docs/1_需求/REQ-001.md',
  version: '',
  phases: [{ phase: 'requirement', status: 'in_progress', rowVersion: 1, allowedActions: [] }],
  body: '顾客可以退货',
  acceptance: '退货成功',
  sortOrder: 0,
  source: 'meeting',
  raisedBy: '王店长',
  confirmedBy: '',
  confirmVia: '',
  currentPhase: 'requirement',
  bodyLocked: false,
  taskCount: 0,
  createdAt: '2026-11-28T00:00:00Z',
  updatedAt: '2026-11-28T00:00:00Z',
  children: [],
  revisions: [],
  storyPoints: 3,
}

function page(url: URL, items: unknown[]) {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/backlog')) return json({ items, total: items.length })
  if (url.pathname.endsWith('/versions')) {
    return json({
      items: [{ id: 'v1', code: 'v1.0', scope: '', status: 'open', phases: [] }],
      total: 1,
    })
  }
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

describe('backlog page', () => {
  it('protects points with the displayed version and reloads a conflicting estimate', async () => {
    const sent: unknown[] = []
    stubFetch((url, init) => {
      if (init?.method === 'PATCH') {
        sent.push(JSON.parse(String(init.body)))
        return json({ error: { code: 'CONFLICT' } }, 409)
      }
      return page(url, [
        { ...requirement, rowVersion: sent.length ? 6 : 5, storyPoints: sent.length ? 8 : 3 },
      ])
    })
    const wrapper = await mountApp('/projects/shop/backlog')
    const estimate = () => wrapper.get('input[name="points-REQ-001"]')
    await vi.waitFor(() => expect(estimate().element).toHaveProperty('value', '3'))
    await estimate().setValue('4')
    await flushPromises()
    expect(sent).toEqual([{ rowVersion: 5, storyPoints: 4 }])
    await vi.waitFor(() => expect(estimate().element).toHaveProperty('value', '8'))
    expect(wrapper.text()).toContain('刚被别人改过')
    wrapper.unmount()
  })

  it('shows the empty backlog and a requirement that can be ranked', async () => {
    stubFetch((url) => page(url, []))
    const empty = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(empty.text()).toContain('暂无待排期需求，可以先登记新想法'))
    expect(empty.text()).toContain('登记需求')
    empty.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, [])
    })
    const closed = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(closed.get('.empty-copy').text()).toBe('暂无待排期需求。'))
    expect(closed.text()).not.toContain('新想法先登记')
    expect(closed.findAll('button').some((button) => button.text() === '登记需求')).toBe(false)
    closed.unmount()

    stubFetch((url, init) => {
      if (init?.method === 'POST') return json(requirement)
      return page(url, [requirement, { ...requirement, code: 'REQ-002', name: '换货' }])
    })
    const data = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(data.text()).toContain('退货'))
    expect(data.text()).toContain('REQ-002')
    const up = data.findAll('button').filter((button) => button.text() === '上移')
    expect(up.length).toBeGreaterThan(1)
    await up[1]?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    const ranked = fetchMock.mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      return url.includes('/rank')
    })
    expect(ranked).toBe(true)
    const requests = fetchMock.mock.calls.map(
      ([item]) => new URL(item instanceof Request ? item.url : String(item), 'http://localhost'),
    )
    expect(requests.filter((u) => u.pathname.endsWith('/backlog'))).toHaveLength(2)
    expect(requests.filter((u) => u.pathname.endsWith('/members'))).toHaveLength(1)
    expect(requests.filter((u) => u.pathname.endsWith('/reviews'))).toHaveLength(1)
    expect(data.get('[role="tab"][aria-selected="true"]').text()).toBe('待排期')
    await data
      .findAll('[role="tab"]')
      .find((b) => b.text() === '当前需求')!
      .trigger('click')
    await vi.waitFor(() =>
      expect(data.get('[data-testid="shell-path"]').text()).toBe('/projects/shop/requirements'),
    )
    data.unmount()
  })

  it('asks for a reason before planning into a version that has passed the gate', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST') {
        bodies.push(typeof init.body === 'string' ? init.body : '')
        return json(requirement)
      }
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            {
              id: 'v1',
              code: 'v1.0',
              scope: '',
              status: 'open',
              phases: [],
              requirementPassed: true,
            },
          ],
          total: 1,
        })
      }
      return page(url, [requirement])
    })
    const wrapper = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(wrapper.text()).toContain('退货'))
    const box = wrapper.get('input[aria-label="REQ-001"]')
    await box.setValue(true)
    const plan = wrapper.findAll('button').find((button) => button.text() === '排进版本')
    await plan?.trigger('click')
    await vi.waitFor(() => wrapper.get('#pool-version'))
    expect((wrapper.get('#pool-version').element as HTMLSelectElement).value).toBe('v1.0')
    await wrapper.get('#pool-version').setValue('v1.0')
    await flushPromises()
    expect(wrapper.find('#plan-reason').exists()).toBe(true)
    const submit = wrapper
      .findAll('button')
      .find((button) => button.text() === '排进版本' && button.attributes('type') === 'submit')
    expect(submit?.attributes('disabled')).toBeDefined()
    await wrapper.get('#plan-reason').setValue('经理决定加入')
    await flushPromises()
    wrapper
      .get('#pool-version')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const sent = JSON.parse(bodies.find((body) => body.includes('经理决定加入')) ?? '{}') as {
      reason?: string
      version?: string
    }
    expect(sent.reason).toBe('经理决定加入')
    expect(sent.version).toBe('v1.0')
    wrapper.unmount()
  })

  it('asks for a version when more than one is open', async () => {
    stubFetch((url) => {
      if (url.pathname.endsWith('/versions')) {
        return json({
          items: [
            { id: 'v1', code: 'v1.0', scope: '', status: 'open', phases: [] },
            { id: 'v2', code: 'v1.1', scope: '', status: 'open', phases: [] },
          ],
          total: 2,
        })
      }
      return page(url, [requirement])
    })
    const wrapper = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(wrapper.text()).toContain('退货'))
    await wrapper.get('input[aria-label="REQ-001"]').setValue(true)
    const plan = wrapper.findAll('button').find((button) => button.text() === '排进版本')
    await plan?.trigger('click')
    await vi.waitFor(() => wrapper.get('#pool-version'))
    const select = wrapper.get('#pool-version').element as HTMLSelectElement
    expect(select.value).toBe('')
    expect(select.textContent).toContain('请选择版本')
    wrapper.unmount()
  })
})

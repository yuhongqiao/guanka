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
  it('shows the empty backlog and a requirement that can be ranked', async () => {
    stubFetch((url) => page(url, []))
    const empty = await mountApp('/projects/shop/backlog')
    await vi.waitFor(() => expect(empty.text()).toContain('需求池是空的'))
    expect(empty.text()).toContain('登记需求')
    empty.unmount()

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
  })
})

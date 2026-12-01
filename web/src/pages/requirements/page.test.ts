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
  priority: 'high',
  docPath: '',
  version: 'v1.0',
  phases: [{ phase: 'requirement', status: 'in_progress', rowVersion: 1, allowedActions: [] }],
  body: '',
  acceptance: '',
  sortOrder: 0,
  source: '',
  raisedBy: '',
  confirmedBy: '',
  confirmVia: '',
  currentPhase: 'requirement',
  bodyLocked: false,
  taskCount: 2,
  createdAt: '2026-11-28T00:00:00Z',
  updatedAt: '2026-11-28T01:00:00Z',
  children: [],
  revisions: [],
}

function page(url: URL, mode: 'empty' | 'data') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements-export')) {
    return json({ filename: 'shop-requirements.csv', body: 'code,name\nREQ-001,退货\n' })
  }
  if (url.pathname.endsWith('/requirements')) {
    const items = mode === 'data' ? [requirement] : []
    return json({ items, total: items.length })
  }
  if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

describe('requirements page', () => {
  it('lists requirements and downloads the csv', async () => {
    stubFetch((url) => page(url, 'empty'))
    const empty = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() =>
      expect(empty.text()).toContain('还没有需求。登记一条，它就会出现在这里。'),
    )
    empty.unmount()

    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:requirements')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    stubFetch((url) => page(url, 'data'))
    const data = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(data.text()).toContain('REQ-001'))
    expect(data.text()).toContain('退货')
    const exportButton = data.findAll('button').find((button) => button.text() === '导出 CSV')
    await exportButton?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    const exported = fetchMock.mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      return url.includes('requirements-export')
    })
    expect(exported).toBe(true)
  })
})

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
  version: 'v1.0',
  phases: [{ phase: 'requirement', status: 'passed', rowVersion: 1, allowedActions: [] }],
  body: '顾客可以退货',
  acceptance: '退货成功\n库存回滚',
  sortOrder: 0,
  source: 'meeting',
  raisedBy: '王店长',
  confirmedBy: '李四',
  confirmVia: '邮件',
  confirmedAt: '2026-11-28T00:00:00Z',
  currentPhase: 'development',
  bodyLocked: true,
  taskCount: 0,
  createdAt: '2026-11-28T00:00:00Z',
  updatedAt: '2026-11-28T00:00:00Z',
  children: [{ code: 'REQ-002', name: '退货补充', relation: 'supplement' }],
  revisions: [{ body: '旧正文', acceptance: '', at: '2026-11-27T00:00:00Z' }],
}

describe('requirement page', () => {
  it('shows the body, acceptance lines, and the locked supplement', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/requirements/REQ-001')) return json(requirement)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/requirements/REQ-001')
    await vi.waitFor(() =>
      expect((page.get('#req-body').element as HTMLTextAreaElement).value).toBe('顾客可以退货'),
    )
    expect(page.text()).toContain('退货成功')
    expect(page.text()).toContain('库存回滚')
    expect(page.text()).toContain('已锁定')
    expect(page.text()).toContain('REQ-002')
    expect(page.text()).toContain('旧正文')
    const body = page.get('#req-body')
    expect(body.attributes('disabled')).toBeDefined()
  })
})

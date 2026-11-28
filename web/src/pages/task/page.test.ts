import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const task = {
  id: '00000000-0000-0000-0000-000000000021',
  code: 'T1',
  ref: 'REQ-001/T1',
  name: '结账',
  phase: 'development',
  status: 'in_progress',
  doneWhen: '能结账',
  evidence: '',
  rowVersion: 2,
  requirement: 'REQ-001',
  version: 'v1.0',
  assigneeName: '开发',
  priority: 1,
  dueOn: '2000-01-01',
  estimateHours: 8,
  spentHours: 2,
  remainingHours: 6,
  overdue: true,
  allowedActions: ['assign', 'edit', 'log_effort', 'complete'],
}

describe('task page', () => {
  it('shows the effort log and the plan', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/efforts')) {
        return json([
          {
            id: '00000000-0000-0000-0000-000000000031',
            actorKind: 'human',
            actorName: '开发',
            spentOn: '2026-11-02',
            hours: 2,
            remainingHours: 6,
            note: '写了',
          },
        ])
      }
      if (url.pathname.includes('/tasks/')) return json(task)
      if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.text()).toContain('结账'))
    expect(page.text()).toContain('能结账')
    expect(page.text()).toContain('写了')
    expect(page.text()).toContain('记工时')
    expect(page.text()).toContain('逾期')
  })
})

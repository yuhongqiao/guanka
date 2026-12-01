import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

describe('project activity page', () => {
  it('filters by person and loads another page', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/members')) {
        return json({
          items: [
            {
              id: 'm1',
              kind: 'human',
              role: 'developer',
              status: 'active',
              name: '李四',
              userId: 'u1',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/activity')) {
        if (url.searchParams.get('userId') === 'u1') {
          return json({
            items: [
              {
                id: 'a2',
                action: 'task.claimed',
                label: 'REQ-001/T1',
                actorKind: 'human',
                actorName: '李四',
                objectType: 'task',
                createdAt: '2026-11-28T00:00:00Z',
              },
            ],
            total: 1,
          })
        }
        return json({ items: [], total: 0 })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/activity')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没有动态。项目里的操作会记在这里。'))
    expect(wrapper.text()).toContain('需求')
    expect(wrapper.text()).toContain('缺陷')
    await wrapper.get('select').setValue('u1')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('李四'))
    expect(wrapper.get('[data-testid="shell-path"]').text()).toContain('userId=u1')
  })
})

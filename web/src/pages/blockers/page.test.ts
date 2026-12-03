import { describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

describe('blockers page', () => {
  it('shows an empty list, an error, and a blocker', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/projects/shop/blockers')
    await vi.waitFor(() =>
      expect(empty.text()).toContain('还没有阻塞。卡住的时候登记一条，写清在等谁。'),
    )
    expect(empty.text()).toContain('登记阻塞')
    empty.unmount()

    stubFetch((url) => {
      if (url.pathname.endsWith('/blockers') || url.pathname.endsWith('/decisions')) {
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/projects/shop/blockers')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    stubFetch((url) => {
      if (url.pathname.endsWith('/blockers')) {
        return json({
          items: [
            {
              id: 'b1',
              summary: '等接口',
              waitingOn: '后端',
              startedOn: '2026-11-28',
              status: 'open',
              requirements: ['REQ-001'],
              dependencyName: '收款接口',
              dependencyStatus: 'received',
              dependencyAgreedOn: '2026-12-20',
              dependencyArrived: true,
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/decisions')) {
        return json({
          items: [
            {
              id: 'd1',
              summary: '先做退货',
              reason: '老板定的',
              impact: '',
              decidedBy: 'ada',
              decidedOn: '2026-11-28',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const data = await mountApp('/projects/shop/blockers')
    await vi.waitFor(() => expect(data.text()).toContain('等接口'))
    expect(data.text()).toContain('先做退货')
    expect(data.text()).toContain('解除')
    const linked = data.get('[data-testid="blocker-dependency"]')
    expect(linked.text()).toContain('收款接口')
    expect(linked.text()).toContain('资料已到')
    expect(linked.text()).toContain('2026-12-20')
    expect(linked.text()).toContain('依赖已到，可以解除')
  })

  it('names the first tab 阻塞 and keeps the page title', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/blockers')
    await vi.waitFor(() => expect(wrapper.get('h1').text()).toContain('阻塞与决策'))
    expect(wrapper.findAll('[role="tab"]').map((tab) => tab.text())).toEqual(['阻塞', '决策'])
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/projects/shop/blockers')
    try {
      await vi.waitFor(() => expect(english.get('h1').text()).toContain('Blockers and decisions'))
      expect(english.findAll('[role="tab"]').map((tab) => tab.text())).toEqual([
        'Blockers',
        'Decisions',
      ])
    } finally {
      english.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })
})

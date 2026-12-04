import { DOMWrapper, flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { queryClient } from '@/api/query'
import { i18n } from '@/i18n'
import { clearToasts, dropDeferred, toasts, UNDO_MS } from '@/lib/toast'
import { json, me, mountApp, overlayPanel, stubFetch } from '@/test/mount'

afterEach(() => {
  dropDeferred()
  clearToasts()
  vi.useRealTimers()
  queryClient.clear()
  vi.unstubAllGlobals()
})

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

  it('reports a blocker with the summary, who it waits on, and the requirements', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    let saved = false
    stubFetch((url, init) => {
      calls.push({
        method: init?.method ?? 'GET',
        path: url.pathname,
        body: String(init?.body ?? ''),
      })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/blockers') && init?.method === 'POST') {
        saved = true
        return json({ id: 'b2' })
      }
      if (url.pathname.endsWith('/blockers') && saved) {
        return json({
          items: [
            {
              id: 'b2',
              summary: '等接口说明',
              waitingOn: '北境银行',
              startedOn: '2026-12-04',
              status: 'open',
              requirements: ['REQ-001'],
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/blockers', queryClient)
    await vi.waitFor(() => expect(wrapper.text()).toContain('登记阻塞'))
    const open = wrapper.findAll('button').find((button) => button.text() === '登记阻塞')
    await open?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => {
      expect(wrapper.element.querySelector('[aria-label="登记阻塞"]')).not.toBeNull()
    })
    const sheet = new DOMWrapper(overlayPanel(wrapper.element, '登记阻塞'))
    await sheet.get('#blocker-summary').setValue('等接口说明')
    await sheet.get('#blocker-waiting').setValue('北境银行')
    await sheet.get('#blocker-requirements').setValue('REQ-001')
    await sheet.get('#report-blocker').trigger('submit')
    await flushPromises()
    const posted = calls.find((call) => call.method === 'POST' && call.path.endsWith('/blockers'))
    expect(posted && JSON.parse(posted.body)).toEqual({
      summary: '等接口说明',
      waitingOn: '北境银行',
      requirements: ['REQ-001'],
    })
    await vi.waitFor(() =>
      expect(toasts.value.some((item) => item.text === '已登记阻塞')).toBe(true),
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('等接口说明'))
    wrapper.unmount()
  })

  it('clears a blocker after the undo wait', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    stubFetch((url, init) => {
      calls.push({
        method: init?.method ?? 'GET',
        path: url.pathname,
        body: String(init?.body ?? ''),
      })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/blockers') && init?.method !== 'POST') {
        return json({
          items: [
            {
              id: 'b1',
              summary: '等接口',
              waitingOn: '后端',
              startedOn: '2026-11-28',
              status: 'open',
              requirements: ['REQ-001'],
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/blockers', queryClient)
    await vi.waitFor(() => expect(wrapper.text()).toContain('解除'))
    vi.useFakeTimers()
    const clear = wrapper.findAll('button').find((button) => button.text() === '解除')
    await clear?.trigger('click')
    expect(toasts.value.some((item) => item.text === '已解除')).toBe(true)
    expect(wrapper.text()).not.toContain('等接口')
    expect(
      calls.some((call) => call.method === 'POST' && call.path.endsWith('/blockers/b1/clear')),
    ).toBe(false)
    await vi.advanceTimersByTimeAsync(UNDO_MS)
    await flushPromises()
    expect(
      calls.some((call) => call.method === 'POST' && call.path.endsWith('/blockers/b1/clear')),
    ).toBe(true)
    wrapper.unmount()
  })

  it('adds a decision with the summary, reason, and impact', async () => {
    const calls: { method: string; path: string; body: string }[] = []
    let saved = false
    stubFetch((url, init) => {
      calls.push({
        method: init?.method ?? 'GET',
        path: url.pathname,
        body: String(init?.body ?? ''),
      })
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/decisions') && init?.method === 'POST') {
        saved = true
        return json({ id: 'd2' })
      }
      if (url.pathname.endsWith('/decisions') && saved) {
        return json({
          items: [
            {
              id: 'd2',
              summary: '先做退货',
              reason: '这版只做退货',
              impact: '结账顺延',
              decidedBy: 'ada',
              decidedOn: '2026-12-04',
            },
          ],
          total: 1,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/blockers?view=decisions', queryClient)
    await vi.waitFor(() => expect(wrapper.text()).toContain('追加决策'))
    const open = wrapper.findAll('button').find((button) => button.text() === '追加决策')
    await open?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => {
      expect(wrapper.element.querySelector('[aria-label="追加决策"]')).not.toBeNull()
    })
    const sheet = new DOMWrapper(overlayPanel(wrapper.element, '追加决策'))
    await sheet.get('#decision-summary').setValue('先做退货')
    await sheet.get('#decision-reason').setValue('这版只做退货')
    await sheet.get('#decision-impact').setValue('结账顺延')
    await sheet.get('#add-decision').trigger('submit')
    await flushPromises()
    const posted = calls.find((call) => call.method === 'POST' && call.path.endsWith('/decisions'))
    expect(posted && JSON.parse(posted.body)).toEqual({
      summary: '先做退货',
      reason: '这版只做退货',
      impact: '结账顺延',
    })
    await vi.waitFor(() =>
      expect(toasts.value.some((item) => item.text === '已追加决策')).toBe(true),
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('先做退货'))
    wrapper.unmount()
  })
})

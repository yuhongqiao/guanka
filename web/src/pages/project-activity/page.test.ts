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
    wrapper.unmount()
  })

  it('appends the next page and restarts when the date range changes', async () => {
    const seen: string[] = []
    stubFetch((url) => {
      seen.push(url.pathname + url.search)
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) {
        const limit = url.searchParams.get('limit')
        const offset = url.searchParams.get('offset')
        if (limit !== '20')
          return json({ error: { code: 'VALIDATION_FAILED', message: 'limit' } }, 422)
        if (url.searchParams.get('from') || url.searchParams.get('to')) {
          return json({
            items: [
              {
                id: 'dated',
                action: 'task.claimed',
                label: '日期内',
                actorKind: 'human',
                actorName: '李四',
                objectType: 'task',
                createdAt: '2026-12-01T00:00:00Z',
              },
            ],
            total: 1,
          })
        }
        if (offset === '20') {
          return json({
            items: [
              {
                id: 'a2',
                action: 'task.claimed',
                label: '第二页',
                actorKind: 'human',
                actorName: '王五',
                objectType: 'task',
                createdAt: '2026-11-28T00:00:00Z',
              },
            ],
            total: 2,
          })
        }
        return json({
          items: [
            {
              id: 'a1',
              action: 'task.claimed',
              label: '第一页',
              actorKind: 'human',
              actorName: '李四',
              objectType: 'task',
              createdAt: '2026-11-28T00:00:00Z',
            },
          ],
          total: 2,
        })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/activity')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第一页'))
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '加载更多')!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第二页'))
    expect(wrapper.text()).toContain('第一页')
    const activityUrls = seen.filter((url) => url.includes('/activity'))
    expect(activityUrls.some((url) => url.includes('offset=20') && url.includes('limit=20'))).toBe(
      true,
    )
    expect(activityUrls.every((url) => url.includes('limit=20'))).toBe(true)
    expect(wrapper.findAll('button').some((button) => button.text() === '加载更多')).toBe(false)
    await wrapper.get('#activity-from').setValue('2026-12-01')
    await vi.waitFor(() =>
      expect(seen.some((url) => url.includes('from=2026-12-01') && url.includes('offset=0'))).toBe(
        true,
      ),
    )
    await wrapper.get('#activity-to').setValue('2026-12-02')
    await vi.waitFor(() =>
      expect(
        seen.some(
          (url) =>
            url.includes('from=2026-12-01') &&
            url.includes('to=2026-12-02') &&
            url.includes('offset=0'),
        ),
      ).toBe(true),
    )
    expect(wrapper.get('#activity-to').attributes('min')).toBe('2026-12-01')
    expect(wrapper.get('#activity-from').attributes('max')).toBe('2026-12-02')
    for (const id of ['activity-from', 'activity-to']) {
      const field = wrapper.get(`#${id}`)
      expect(field.classes()).toContain('border-line')
      expect(field.classes()).toContain('h-8')
      expect(field.attributes('type')).toBe('date')
      expect(wrapper.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }
    wrapper.unmount()
  })

  it('loads only the first page when a used filter comes back', async () => {
    const seen: string[] = []
    const rows = (prefix: string) =>
      Array.from({ length: 20 }, (_, index) => ({
        id: `${prefix}-${index + 1}`,
        action: 'task.claimed',
        label: `${prefix}-${String(index + 1).padStart(2, '0')}`,
        actorKind: 'human',
        actorName: '李四',
        objectType: 'task',
        createdAt: '2026-11-28T00:00:00Z',
      }))
    stubFetch((url) => {
      seen.push(url.pathname + url.search)
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) {
        if (url.searchParams.get('from') || url.searchParams.get('to')) {
          return json({ items: rows('dated').slice(0, 1), total: 1 })
        }
        if (url.searchParams.get('offset') === '20') return json({ items: rows('p2'), total: 40 })
        return json({ items: rows('p1'), total: 40 })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/activity')
    await vi.waitFor(() => expect(wrapper.text()).toContain('p1-01'))
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '加载更多')!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('p2-01'))
    await wrapper.get('#activity-from').setValue('2026-12-01')
    await vi.waitFor(() => expect(wrapper.text()).toContain('dated-01'))
    const mark = seen.length
    await wrapper.get('#activity-from').setValue('')
    await vi.waitFor(() => {
      const back = seen.slice(mark).filter((url) => url.includes('/activity'))
      expect(back).toHaveLength(1)
      expect(back[0]).toContain('offset=0')
      expect(back[0]).not.toContain('from=')
    })
    await flushPromises()
    const back = seen.slice(mark).filter((url) => url.includes('/activity'))
    expect(back).toHaveLength(1)
    expect(wrapper.findAll('ul.space-y-2 > li')).toHaveLength(20)
    expect(wrapper.text()).toContain('p1-20')
    expect(wrapper.text()).not.toContain('p2-')
    wrapper.unmount()
  })

  it('keeps loaded rows when the next page fails, then retries', async () => {
    const seen: string[] = []
    let release: ((response: Response) => void) | undefined
    let nextCalls = 0
    const row = (id: string, label: string) => ({
      id,
      action: 'task.claimed',
      label,
      actorKind: 'human',
      actorName: '李四',
      objectType: 'task',
      createdAt: '2026-11-28T00:00:00Z',
    })
    stubFetch((url) => {
      seen.push(url.pathname + url.search)
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) {
        if (url.searchParams.get('offset') === '20') {
          nextCalls += 1
          if (nextCalls === 1) {
            return new Promise<Response>((resolve) => {
              release = resolve
            })
          }
          return json({ items: [row('a2', '第二页')], total: 2 })
        }
        return json({ items: [row('a1', '第一页')], total: 2 })
      }
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/activity')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第一页'))
    const more = wrapper.findAll('button').find((button) => button.text() === '加载更多')!
    const pending = more.trigger('click')
    await vi.waitFor(() => expect(more.attributes('aria-busy')).toBe('true'))
    expect(more.text()).toBe('加载更多')
    expect(wrapper.text()).toContain('第一页')
    release!(json({ error: { code: 'INTERNAL', message: 'boom' } }, 500))
    await pending
    await vi.waitFor(() => expect(wrapper.get('[role="alert"]').text()).toContain('服务暂时不可用'))
    expect(wrapper.text()).toContain('第一页')
    expect(wrapper.text()).not.toContain('第二页')
    expect(wrapper.findAll('button').some((button) => button.text() === '加载更多')).toBe(false)
    await wrapper.get('[role="alert"] button').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第二页'))
    expect(wrapper.text()).toContain('第一页')
    const nextUrls = seen.filter((url) => url.includes('/activity') && url.includes('offset=20'))
    expect(nextUrls).toHaveLength(2)
    expect(nextUrls.every((url) => url.includes('limit=20'))).toBe(true)
    wrapper.unmount()
  })
})

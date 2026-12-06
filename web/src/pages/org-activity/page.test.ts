import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { me, mountApp } from '@/test/mount'

const item = {
  id: '00000000-0000-0000-0000-0000000000a1',
  action: 'department.created',
  actorKind: 'human',
  actorName: 'Ada',
  createdAt: '2026-11-28T01:00:00Z',
  label: '新建了研发',
  objectType: 'department',
  project: 'shop',
}

function install(answer: (url: URL) => Response | Promise<Response>) {
  const seen: string[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : new Request(String(input), init)
      seen.push(request.url)
      return answer(new URL(request.url))
    }),
  )
  return seen
}

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('company activity', () => {
  it('shows loading, an empty feed, an error, and filters the feed', async () => {
    install((url) => {
      if (url.pathname === '/api/activity') return new Promise<Response>(() => {})
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const loading = await mountApp('/org/activity')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/org/activity')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有动态。组织里的操作会记在这里。'))
    empty.unmount()

    install((url) => {
      if (url.pathname === '/api/activity')
        return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      if (url.pathname === '/api/auth/me') return json(me)
      return json({ items: [], total: 0 })
    })
    const failed = await mountApp('/org/activity')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()

    const seen = install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') {
        return json({
          items: [{ id: '1', code: 'shop', name: '门店收银', myRole: 'manager' }],
          total: 1,
        })
      }
      if (url.pathname === '/api/users') return json({ items: [me], total: 1 })
      if (url.pathname === '/api/activity') {
        const limit = Number(url.searchParams.get('limit') ?? '20')
        const offset = Number(url.searchParams.get('offset') ?? '0')
        if (limit > 20) return json({ error: { code: 'VALIDATION_FAILED', message: 'limit' } }, 422)
        const second = { ...item, id: '00000000-0000-0000-0000-0000000000a2', label: '第二页' }
        if (url.searchParams.get('from') || url.searchParams.get('to')) {
          return json({ items: [{ ...item, id: 'dated', label: '日期内' }], total: 1 })
        }
        if (offset === 0) return json({ items: [item], total: 2 })
        if (offset === 20) return json({ items: [second], total: 2 })
        return json({ items: [], total: 2 })
      }
      return json({ items: [], total: 0 })
    })
    const data = await mountApp('/org/activity?project=shop')
    await vi.waitFor(() => expect(data.text()).toContain('新建了研发'))
    expect(data.text()).toContain('Ada')
    expect(data.text()).toContain('shop')
    expect((data.findAll('select')[0]?.element as HTMLSelectElement).value).toBe('shop')
    await data.findAll('select')[1]!.setValue(me.id)
    await flushPromises()
    await vi.waitFor(() => expect(seen.some((url) => url.includes(`userId=${me.id}`))).toBe(true))
    const more = data.findAll('button').find((button) => button.text() === '加载更多')
    await more!.trigger('click')
    await vi.waitFor(() => expect(data.text()).toContain('第二页'))
    expect(data.text()).toContain('新建了研发')
    const activityUrls = seen.filter((url) => url.includes('/api/activity'))
    expect(activityUrls.some((url) => url.includes('offset=20') && url.includes('limit=20'))).toBe(
      true,
    )
    expect(activityUrls.every((url) => url.includes('limit=20'))).toBe(true)
    expect(data.findAll('button').some((button) => button.text() === '加载更多')).toBe(false)
    await data.get('#org-activity-from').setValue('2026-12-01')
    await vi.waitFor(() =>
      expect(seen.some((url) => url.includes('from=2026-12-01') && url.includes('offset=0'))).toBe(
        true,
      ),
    )
    await data.get('#org-activity-to').setValue('2026-12-03')
    await vi.waitFor(() =>
      expect(
        seen.some(
          (url) =>
            url.includes('from=2026-12-01') &&
            url.includes('to=2026-12-03') &&
            url.includes('offset=0'),
        ),
      ).toBe(true),
    )
    expect(data.get('#org-activity-to').attributes('min')).toBe('2026-12-01')
    expect(data.get('#org-activity-from').attributes('max')).toBe('2026-12-03')
    for (const id of ['org-activity-from', 'org-activity-to']) {
      const field = data.get(`#${id}`)
      expect(field.classes()).toContain('border-line')
      expect(field.classes()).toContain('h-8')
      expect(field.attributes('type')).toBe('date')
      expect(data.get(`label[for="${id}"]`).attributes('for')).toBe(id)
    }
    data.unmount()
  })

  it('loads only the first page when a used filter comes back', async () => {
    const rows = (prefix: string) =>
      Array.from({ length: 20 }, (_, index) => ({
        ...item,
        id: `${prefix}-${index + 1}`,
        label: `${prefix}-${String(index + 1).padStart(2, '0')}`,
      }))
    const seen = install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
      if (url.pathname === '/api/users') return json({ items: [], total: 0 })
      if (url.pathname === '/api/activity') {
        if (url.searchParams.get('from') || url.searchParams.get('to')) {
          return json({ items: rows('dated').slice(0, 1), total: 1 })
        }
        if (url.searchParams.get('offset') === '20') return json({ items: rows('p2'), total: 40 })
        return json({ items: rows('p1'), total: 40 })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/org/activity')
    await vi.waitFor(() => expect(page.text()).toContain('p1-01'))
    await page
      .findAll('button')
      .find((button) => button.text() === '加载更多')!
      .trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('p2-01'))
    await page.get('#org-activity-from').setValue('2026-12-01')
    await vi.waitFor(() => expect(page.text()).toContain('dated-01'))
    const mark = seen.length
    await page.get('#org-activity-from').setValue('')
    await vi.waitFor(() => {
      const back = seen.slice(mark).filter((url) => url.includes('/api/activity'))
      expect(back).toHaveLength(1)
      expect(back[0]).toContain('offset=0')
      expect(back[0]).not.toContain('from=')
    })
    await flushPromises()
    const back = seen.slice(mark).filter((url) => url.includes('/api/activity'))
    expect(back).toHaveLength(1)
    expect(page.findAll('ul.space-y-2 > li')).toHaveLength(20)
    expect(page.text()).toContain('p1-20')
    expect(page.text()).not.toContain('p2-')
    page.unmount()
  })

  it('keeps loaded rows when the next page fails, then retries', async () => {
    let release: ((response: Response) => void) | undefined
    let nextCalls = 0
    const seen = install((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [], total: 0 })
      if (url.pathname === '/api/users') return json({ items: [], total: 0 })
      if (url.pathname === '/api/activity') {
        const offset = url.searchParams.get('offset')
        if (offset === '20') {
          nextCalls += 1
          if (nextCalls === 1) {
            return new Promise<Response>((resolve) => {
              release = resolve
            })
          }
          return json({
            items: [{ ...item, id: '00000000-0000-0000-0000-0000000000a2', label: '第二页' }],
            total: 2,
          })
        }
        return json({ items: [item], total: 2 })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/org/activity')
    await vi.waitFor(() => expect(page.text()).toContain('新建了研发'))
    const more = page.findAll('button').find((button) => button.text() === '加载更多')!
    const pending = more.trigger('click')
    await vi.waitFor(() => expect(more.attributes('aria-busy')).toBe('true'))
    expect(more.text()).toBe('加载更多')
    expect(page.text()).toContain('新建了研发')
    release!(json({ error: { code: 'INTERNAL', message: 'boom' } }, 500))
    await pending
    await vi.waitFor(() => expect(page.get('[role="alert"]').text()).toContain('服务暂时不可用'))
    expect(page.text()).toContain('新建了研发')
    expect(page.text()).not.toContain('第二页')
    expect(page.findAll('button').some((button) => button.text() === '加载更多')).toBe(false)
    await page.get('[role="alert"] button').trigger('click')
    await vi.waitFor(() => expect(page.text()).toContain('第二页'))
    expect(page.text()).toContain('新建了研发')
    const nextUrls = seen.filter(
      (url) => url.includes('/api/activity') && url.includes('offset=20'),
    )
    expect(nextUrls).toHaveLength(2)
    expect(nextUrls.every((url) => url.includes('limit=20'))).toBe(true)
    page.unmount()
  })
})

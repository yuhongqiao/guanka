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
        return json({ items: limit > 20 ? [item, item] : [item], total: 2 })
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
    await vi.waitFor(() => expect(seen.some((url) => url.includes('limit=40'))).toBe(true))
    data.unmount()
  })
})

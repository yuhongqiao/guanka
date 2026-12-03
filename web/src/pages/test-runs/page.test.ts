import { DOMWrapper, flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = { id: 'p', code: 'shop', name: '门店', myRole: 'tester' }
const person = {
  id: 'u1',
  kind: 'human',
  userId: '00000000-0000-0000-0000-0000000000d1',
  name: 'Ada',
  role: 'tester',
  status: 'active',
}
const run = {
  id: 't1',
  code: 'TR-1',
  name: '第一轮',
  version: 'v1.0',
  ownerId: person.userId,
  ownerName: 'Ada',
  status: 'not_started',
  total: 4,
  executed: 3,
  passed: 1,
  failed: 1,
  blocked: 0,
  skipped: 1,
  pending: 1,
  passRate: 50,
  allowedActions: ['edit', 'add', 'record'],
  cases: [],
  updatedAt: '2026-11-30T00:00:00Z',
  startsOn: '2026-12-01',
  endsOn: '2026-12-02',
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/members')) return json({ items: [person], total: 1 })
  if (url.pathname.endsWith('/versions')) {
    return json({
      items: [{ id: 'v', code: 'v1.0', scope: '', status: 'open', phases: [] }],
      total: 1,
    })
  }
  if (url.pathname === '/api/projects/shop/test-runs') {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'POST') return json(run)
    const items = mode === 'data' ? [run] : []
    return json({ items, total: mode === 'data' ? 60 : 0 })
  }
  if (url.pathname.endsWith('/test-runs/TR-1')) return json(run)
  return json({ items: [], total: 0 })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

function ownedForm(element: Element) {
  const control = element as HTMLButtonElement
  return control.form instanceof HTMLFormElement ? control.form : element.closest('form')
}

async function submit(wrapper: Awaited<ReturnType<typeof mountApp>>, testid: string) {
  const form = ownedForm(wrapper.get(`[data-testid="${testid}"]`).element)
  expect(form).toBeInstanceOf(HTMLFormElement)
  await new DOMWrapper(form as HTMLFormElement).trigger('submit')
  await flushPromises()
}

async function requestText(call: unknown[]) {
  const init = call[1] as RequestInit | undefined
  if (typeof init?.body === 'string') return init.body
  const input = call[0]
  if (input instanceof Request) return input.clone().text()
  return ''
}

describe('test runs page', () => {
  it('shows loading, an empty list, and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/test-runs')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/test-runs')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有测试单'))
    expect(empty.text()).toContain('建测试单')
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/test-runs')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    failed.unmount()
  })

  it('filters and creates a run without choosing an owner', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/test-runs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('第一轮'))
    expect(wrapper.get('.cell-clip').attributes('title')).toBe('第一轮')
    expect(wrapper.text()).toContain('50% · 跳过 1 · 未执行 1')
    expect(wrapper.text()).toContain('3/4')

    await wrapper.get('[data-testid="filter-status"]').setValue('not_started')
    await flushPromises()
    const next = wrapper.findAll('button').find((button) => button.text() === '下一页')
    await next?.trigger('click')
    await flushPromises()
    const header = (label: string) =>
      wrapper.findAll('th button').find((button) => button.text() === label)
    await header('名称')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="ascending"]').text()).toContain('名称')
    await header('名称')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('名称')

    const create = wrapper.findAll('button').find((button) => button.text() === '建测试单')
    await create?.trigger('click')
    await wrapper.get('[data-testid="run-name"]').setValue('第一轮')
    await wrapper.get('[data-testid="run-version"]').setValue('v1.0')
    expect((wrapper.get('[data-testid="run-owner"]').element as HTMLSelectElement).value).toBe('')
    await submit(wrapper, 'run-save')

    const fetchMock = vi.mocked(fetch)
    const urls = fetchMock.mock.calls.map((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]),
    )
    expect(urls.some((url) => url.includes('status=not_started'))).toBe(true)
    expect(urls.some((url) => url.includes('offset=20'))).toBe(true)
    expect(urls.some((url) => url.includes('sort=name') && url.includes('order=asc'))).toBe(true)
    expect(urls.some((url) => url.includes('sort=name') && url.includes('order=desc'))).toBe(true)
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(
      bodies.some(
        (body) => body.includes('第一轮') && body.includes('v1.0') && !body.includes('ownerId'),
      ),
    ).toBe(true)
    wrapper.unmount()
  })

  it('says nothing matches a filter, and stays quiet on a closed project', async () => {
    stubFetch((url, init) => page(url, init, 'empty'))
    const filtered = await mountApp('/projects/shop/test-runs?q=missing')
    await vi.waitFor(() => expect(filtered.text()).toContain('没有符合条件的测试单。'))
    expect(filtered.text()).not.toContain('还没有测试单')
    const creates = filtered.findAll('button').filter((button) => button.text() === '建测试单')
    expect(creates).toHaveLength(1)
    filtered.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, init, 'empty')
    })
    const closed = await mountApp('/projects/shop/test-runs')
    await vi.waitFor(() => expect(closed.text()).toContain('还没有测试单。'))
    expect(closed.findAll('button').some((button) => button.text() === '建测试单')).toBe(false)
    closed.unmount()
  })
})

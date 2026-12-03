import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearToasts, toasts } from '@/lib/toast'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const member = {
  id: '00000000-0000-0000-0000-0000000000d1',
  kind: 'user',
  userId: '00000000-0000-0000-0000-0000000000d1',
  name: '开发',
  role: 'developer',
  status: 'active',
}

const bug = {
  id: '00000000-0000-0000-0000-0000000000b1',
  code: 'BUG-1',
  title: '打不开',
  severity: 1,
  priority: 2,
  kind: 'code',
  status: 'active',
  rowVersion: 1,
  steps: '见步骤',
  stepsHtml: '<p>点两下</p>',
  activations: 0,
  reporterKind: 'user',
  reporterName: 'Ada',
  updatedAt: '2026-11-28T00:00:00Z',
  createdAt: '2026-11-28T00:00:00Z',
  allowedActions: ['edit'],
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/members')) return json({ items: [member], total: 1 })
  if (url.pathname.endsWith('/versions'))
    return json({
      items: [{ id: 'v', code: 'v1.0', scope: '', status: 'open', phases: [] }],
      total: 1,
    })
  if (url.pathname.endsWith('/requirements')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/bugs-export'))
    return json({ filename: 'shop-bugs.csv', body: 'code,title\nBUG-1,打不开\n' })
  if (
    url.pathname.endsWith('/bug-batches/assign') ||
    url.pathname.endsWith('/bug-batches/resolve')
  ) {
    return json({ items: [bug], total: 1 })
  }
  if (url.pathname.endsWith('/bugs')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'POST') return json(bug)
    const items = mode === 'data' ? [bug] : []
    return json({ items, total: mode === 'data' ? 60 : 0 })
  }
  return json({ items: [], total: 0 })
}

async function check(wrapper: Awaited<ReturnType<typeof mountApp>>) {
  const box = wrapper.get('input[type="checkbox"]')
  ;(box.element as HTMLInputElement).checked = true
  await box.trigger('change')
}

async function requestText(call: unknown[]) {
  const init = call[1] as RequestInit | undefined
  if (typeof init?.body === 'string') return init.body
  const input = call[0]
  if (input instanceof Request) return input.clone().text()
  return ''
}

afterEach(() => {
  clearToasts()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('bugs page', () => {
  it('shows loading, an empty list, and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(empty.text()).toContain('缺陷记在这里'))
    expect(empty.text()).toContain('提缺陷')
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    const retry = failed.findAll('button').find((button) => button.text() === '重试')
    await retry?.trigger('click')
    await flushPromises()
    failed.unmount()
  })

  it('filters, pages, exports, reports, and updates a batch', async () => {
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:bugs')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(wrapper.get('.cell-clip').attributes('title')).toBe('打不开')
    expect(wrapper.text()).toContain('致命')

    await wrapper.get('[data-testid="filter-status"]').setValue('active')
    await flushPromises()
    const search = wrapper.get('[data-testid="bug-search"]')
    expect(search.attributes('placeholder')).toBe('搜索编号或标题')
    expect(search.attributes('aria-label')).toBe('搜索编号或标题')
    await search.setValue('收银台')
    await search.trigger('keydown.enter')
    await flushPromises()
    const mine = wrapper.findAll('button').find((button) => button.text() === '指派给我')
    await mine?.trigger('click')
    await flushPromises()
    const next = wrapper.findAll('button').find((button) => button.text() === '下一页')
    await next?.trigger('click')
    await flushPromises()
    const exportButton = wrapper.findAll('button').find((button) => button.text() === '导出 CSV')
    await exportButton?.trigger('click')
    await flushPromises()

    const fetchMock = vi.mocked(fetch)
    const urls = fetchMock.mock.calls.map((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]),
    )
    expect(urls.some((url) => url.includes('status=active'))).toBe(true)
    expect(urls.some((url) => url.includes('search=') && url.includes('limit=20'))).toBe(true)
    expect(urls.some((url) => url.includes('assignee=me') && url.includes('limit=20'))).toBe(true)
    expect(urls.some((url) => url.includes('offset=20'))).toBe(true)
    const header = (label: string) =>
      wrapper.findAll('th button').find((button) => button.text() === label)
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('编号')
    await header('编号')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="ascending"]').text()).toContain('编号')
    await header('编号')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('编号')
    const sorted = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(sorted.some((url) => url.includes('sort=number') && url.includes('order=asc'))).toBe(
      true,
    )
    expect(sorted.some((url) => url.includes('sort=number') && url.includes('order=desc'))).toBe(
      true,
    )
    expect(urls.some((url) => url.includes('bugs-export'))).toBe(true)

    const create = wrapper.findAll('button').find((button) => button.text() === '提缺陷')
    await create?.trigger('click')
    await wrapper.get('[data-testid="bug-title"]').setValue('打不开')
    await wrapper.get('[data-testid="bug-save"]').trigger('click')
    await flushPromises()
    expect(toasts.value.some((item) => item.text === '已保存')).toBe(true)
    clearToasts()
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('打不开'))).toBe(true)

    await check(wrapper)
    const assign = wrapper.findAll('button').find((button) => button.text() === '批量指派')
    await assign?.trigger('click')
    await wrapper.get('[data-testid="assign-person"]').setValue(`user:${member.userId}`)
    const saveAssign = wrapper.findAll('button').find((button) => button.text() === '保存')
    await saveAssign?.trigger('click')
    await flushPromises()
    const assigned = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(assigned.some((body) => body.includes(member.userId))).toBe(true)

    await check(wrapper)
    const resolve = wrapper.findAll('button').find((button) => button.text() === '批量解决')
    await resolve?.trigger('click')
    await wrapper.get('[data-testid="resolve-kind"]').setValue('duplicate')
    await flushPromises()
    expect(wrapper.text()).toContain('重复的缺陷')
    await wrapper.get('[data-testid="resolve-kind"]').setValue('external')
    const saveResolve = wrapper
      .findAll('button')
      .filter((button) => button.text() === '保存')
      .at(-1)
    await saveResolve?.trigger('click')
    await flushPromises()
    const resolved = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(resolved.some((body) => body.includes('external'))).toBe(true)
  })

  it('walks the shared pager and returns to the first page when the word changes', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/bugs?offset=20')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(wrapper.get('[data-testid="list-pager"]').text()).toContain('第 2 / 3 页')
    const search = wrapper.get('[data-testid="bug-search"]')
    await search.setValue('收银台')
    await search.trigger('keydown.enter')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="list-pager"]').text()).toContain('第 1 / 3 页'),
    )
    expect(
      (wrapper.get('[data-testid="list-pager"]').findAll('button')[0]?.element as HTMLButtonElement)
        .disabled,
    ).toBe(true)
    await wrapper.get('[data-testid="list-pager"]').findAll('button')[1]?.trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="list-pager"]').findAll('button')[1]?.trigger('click')
    await flushPromises()
    const last = wrapper.get('[data-testid="list-pager"]')
    expect(last.text()).toContain('第 3 / 3 页')
    expect((last.findAll('button')[1]?.element as HTMLButtonElement).disabled).toBe(true)
    await search.setValue('')
    await flushPromises()
    const urls = vi
      .mocked(fetch)
      .mock.calls.map((call) => String(call[0] instanceof Request ? call[0].url : call[0]))
    expect(urls.some((url) => url.includes('search=') && !url.includes('offset=20'))).toBe(true)
    wrapper.unmount()

    i18n.global.locale.value = 'en'
    const english = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() =>
      expect(english.get('[data-testid="list-pager"]').text()).toContain('Page 1 of 3'),
    )
    english.unmount()
    i18n.global.locale.value = 'zh-CN'
  })

  it('says nothing matches a filter, and stays quiet on a closed project', async () => {
    stubFetch((url, init) => page(url, init, 'empty'))
    const filtered = await mountApp('/projects/shop/bugs?q=missing')
    await vi.waitFor(() => expect(filtered.text()).toContain('没有符合条件的缺陷。'))
    expect(filtered.text()).not.toContain('缺陷记在这里')
    const creates = filtered.findAll('button').filter((button) => button.text() === '提缺陷')
    expect(creates).toHaveLength(1)
    filtered.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, init, 'empty')
    })
    const closed = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(closed.text()).toContain('还没有缺陷。'))
    expect(closed.findAll('button').some((button) => button.text() === '提缺陷')).toBe(false)
    closed.unmount()
  })
})

import { DOMWrapper, flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearToasts } from '@/lib/toast'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const requirement = { id: 'r1', code: 'REQ-001', name: '退货' }

const item = {
  id: 'c1',
  code: 'C-1',
  title: '能退货',
  requirement: 'REQ-001',
  kind: 'functional',
  priority: 2,
  status: 'active',
  latestResult: 'fail',
  rowVersion: 1,
  updatedAt: '2026-11-30T00:00:00Z',
  allowedActions: ['edit'],
  steps: [{ action: '点退货', expected: '出现表单' }],
  executions: [],
  bugs: [],
  precondition: '已登录',
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements')) return json({ items: [requirement], total: 1 })
  if (url.pathname.endsWith('/versions'))
    return json({
      items: [{ id: 'v', code: 'v1.0', scope: '', status: 'open', phases: [] }],
      total: 1,
    })
  if (url.pathname.endsWith('/case-coverage')) {
    return json({
      items: [
        {
          requirement: 'REQ-001',
          name: '退货',
          caseCount: 0,
          passed: 0,
          failed: 0,
          blocked: 0,
          skipped: 0,
          notRun: 0,
        },
      ],
      total: 1,
    })
  }
  if (url.pathname === '/api/projects/shop/cases') {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (init?.method === 'POST') return json(item)
    const items = mode === 'data' ? [item] : []
    return json({ items, total: mode === 'data' ? 60 : 0 })
  }
  return json({ items: [], total: 0 })
}

afterEach(() => {
  clearToasts()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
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

describe('cases page', () => {
  it('keeps the last result and links the reasons; filters before paging', async () => {
    let filter = ''
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/cases')) {
        filter = url.searchParams.get('retest') ?? ''
        return json({
          items: [
            {
              ...item,
              latestResult: 'pass',
              retest: { change: 'REQ-002', regression: ['BUG-3'], waiting: ['BUG-4'] },
            },
          ],
          total: 1,
        })
      }
      return page(url, init, 'data')
    })
    const w = await mountApp('/projects/shop/cases?offset=50')
    await vi.waitFor(() => expect(w.get('[data-testid="case-list"]').text()).toContain('BUG-3'))
    expect(w.get('[data-testid="case-list"]').text()).toContain('通过')
    expect(w.get('a[href$="/bugs/BUG-4"]').text()).toContain('待修复')
    expect(w.get('a[href$="/requirements/REQ-002"]').text()).toContain('变更待重测')
    await w.get('[data-testid="filter-retest"]').setValue('regression')
    await vi.waitFor(() => expect(filter).toBe('regression'))
    w.unmount()
  })
  it('filters by module without losing other filters and prefills the matching requirement', async () => {
    let params = new URLSearchParams()
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/cases')) params = url.searchParams
      return page(url, init, 'data')
    })
    const w = await mountApp('/projects/shop/cases?offset=20&retest=change&priority=2')
    const moduleButton = () => w.get('[data-testid="case-list"] tbody button')
    await vi.waitFor(() => expect(moduleButton().text()).toBe('退货'))
    expect(w.get('[data-testid="filter-requirement"]').text()).toContain('退货 · REQ-001')
    await moduleButton().trigger('click')
    await vi.waitFor(() => expect(params.get('requirement')).toBe('REQ-001'))
    expect(params.get('offset')).toBe('0')
    expect(params.get('retest')).toBe('change')
    expect(params.get('priority')).toBe('2')
    expect(moduleButton().attributes('aria-pressed')).toBe('true')
    await w
      .findAll('button')
      .find((b) => b.text() === '建用例')!
      .trigger('click')
    expect(w.get('[data-testid="case-requirement"]').element).toHaveProperty('value', 'REQ-001')
    await w
      .findAll('button')
      .find((b) => b.text() === '取消')!
      .trigger('click')
    await moduleButton().trigger('click')
    await vi.waitFor(() => expect(params.has('requirement')).toBe(false))
    expect(params.get('retest')).toBe('change')
    w.unmount()
  })

  it('shows loading, an empty list, and an error', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(empty.text()).toContain('还没有用例'))
    expect(empty.text()).toContain('建用例')
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    const retry = failed.findAll('button').find((button) => button.text() === '重试')
    await retry?.trigger('click')
    await flushPromises()
    failed.unmount()
  })

  it('filters, pages, and creates a case', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    const wrapper = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(wrapper.text()).toContain('能退货'))
    expect(wrapper.text()).toContain('失败')
    expect(wrapper.get('.cell-clip').attributes('title')).toBe('能退货')

    await wrapper.get('[data-testid="filter-kind"]').setValue('api')
    await flushPromises()
    const search = wrapper.get('[data-testid="case-search"]')
    expect(search.attributes('placeholder')).toBe('搜索编号、标题或功能模块')
    await search.setValue('退货')
    await search.trigger('keydown.enter')
    await flushPromises()
    const next = wrapper.findAll('button').find((button) => button.text() === '下一页')
    await next?.trigger('click')
    await flushPromises()
    const header = (label: string) =>
      wrapper.findAll('th button').find((button) => button.text() === label)
    await header('更新时间')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="ascending"]').text()).toContain('更新时间')
    await header('更新时间')?.trigger('click')
    await flushPromises()
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('更新时间')

    const create = wrapper.findAll('button').find((button) => button.text() === '建用例')
    await create?.trigger('click')
    await wrapper.get('[data-testid="case-title"]').setValue('能退货')
    await wrapper.get('[data-testid="case-requirement"]').setValue('REQ-001')
    await wrapper.get('[data-testid="step-action-0"]').setValue('点退货')
    await wrapper.get('[data-testid="step-expected-0"]').setValue('出现表单')
    await submit(wrapper, 'case-save')

    const fetchMock = vi.mocked(fetch)
    const urls = fetchMock.mock.calls.map((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]),
    )
    expect(urls.some((url) => url.includes('kind=api'))).toBe(true)
    expect(urls.some((url) => url.includes('search=') && url.includes('limit=20'))).toBe(true)
    expect(urls.some((url) => url.includes('offset=20'))).toBe(true)
    expect(urls.some((url) => url.includes('sort=updated') && url.includes('order=asc'))).toBe(true)
    expect(urls.some((url) => url.includes('sort=updated') && url.includes('order=desc'))).toBe(
      true,
    )
    const bodies = await Promise.all(fetchMock.mock.calls.map((call) => requestText(call)))
    expect(bodies.some((body) => body.includes('能退货') && body.includes('REQ-001'))).toBe(true)

    const coverage = wrapper.findAll('button').find((button) => button.text() === '需求覆盖')
    await coverage?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.text()).toContain('没有用例'))
    expect(wrapper.get('.cell-clip').attributes('title')).toBe('退货')
    wrapper.unmount()
  })

  it('says nothing matches a filter, and stays quiet on a closed project', async () => {
    stubFetch((url, init) => page(url, init, 'empty'))
    const filtered = await mountApp('/projects/shop/cases?q=missing')
    await vi.waitFor(() => expect(filtered.text()).toContain('没有符合条件的用例。'))
    expect(filtered.text()).not.toContain('还没有用例')
    const creates = filtered.findAll('button').filter((button) => button.text() === '建用例')
    expect(creates).toHaveLength(1)
    filtered.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, status: 'closed' })
      return page(url, init, 'empty')
    })
    const closed = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(closed.text()).toContain('还没有用例。'))
    expect(closed.findAll('button').some((button) => button.text() === '建用例')).toBe(false)
    closed.unmount()
  })

  it('hides create for a guest', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'guest' })
      return page(url, init, 'empty')
    })
    const wrapper = await mountApp('/projects/shop/cases')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没有用例'))
    expect(wrapper.text()).not.toContain('建用例')
    wrapper.unmount()
  })
})

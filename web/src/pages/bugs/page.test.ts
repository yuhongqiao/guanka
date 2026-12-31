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
  allowedActions: ['edit', 'assign', 'resolve'],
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
  it('keeps the ledger usable during module errors and filters without granting settings access', async () => {
    const id = '00000000-0000-0000-0000-000000000033'
    let requests = 0
    const queries: URLSearchParams[] = []
    let finish!: (value: Response) => void
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/bug-modules')) {
        requests++
        if (requests === 1)
          return new Promise<Response>((resolve) => {
            finish = resolve
          })
        return json({ canManage: false, items: [{ id, name: '订单结算', rowVersion: 1 }] })
      }
      if (url.pathname.endsWith('/bugs')) queries.push(url.searchParams)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs?open=1&priority=2&offset=20')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    const moduleFilter = '.filter-bar select[aria-label="功能模块"]'
    expect(wrapper.find(moduleFilter).exists()).toBe(false)
    finish(json({ error: { code: 'INTERNAL', message: 'failed' } }, 500))
    await vi.waitFor(() => expect(wrapper.text()).toContain('模块加载失败'))
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('模块加载失败'))!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.find(moduleFilter).exists()).toBe(true))
    expect(wrapper.find('aside[aria-label="功能模块"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('模块设置')
    await check(wrapper)
    await wrapper.get(moduleFilter).setValue(id)
    await vi.waitFor(() => expect(queries.at(-1)?.get('moduleId')).toBe(id))
    expect(queries.at(-1)?.get('open')).toBe('true')
    expect(queries.at(-1)?.get('priority')).toBe('2')
    expect(queries.at(-1)?.has('offset')).toBe(false)
    expect(wrapper.find('tbody input:checked').exists()).toBe(false)
    await wrapper.get(moduleFilter).setValue('none')
    await vi.waitFor(() => expect(queries.at(-1)?.get('moduleId')).toBe('none'))
    await wrapper.get(moduleFilter).setValue('')
    await vi.waitFor(() => expect(queries.at(-1)?.has('moduleId')).toBe(false))
    expect(queries.at(-1)?.get('priority')).toBe('2')
    expect(requests).toBe(2)
    wrapper.unmount()
  })

  it('keeps an obsolete module visible and removable from a bookmarked view', async () => {
    const queries: URLSearchParams[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/bugs')) queries.push(url.searchParams)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp(
      '/projects/shop/bugs?moduleId=00000000-0000-0000-0000-000000000033&open=1',
    )
    const filter = '.filter-bar select[aria-label="功能模块"]'
    await vi.waitFor(() => expect(wrapper.get(filter).text()).toContain('模块已不存在'))
    await wrapper.get(filter).setValue('')
    await vi.waitFor(() => expect(queries.at(-1)?.has('moduleId')).toBe(false))
    expect(queries.at(-1)?.get('open')).toBe('true')
    expect(wrapper.find(filter).exists()).toBe(false)
    wrapper.unmount()
  })

  it('selects only the visible page, resets conflicting filters, and loads pickers on demand', async () => {
    const calls: URL[] = []
    stubFetch((url, init) => {
      calls.push(url)
      if (url.searchParams.get('status') === 'resolved')
        return json({
          items: [
            {
              ...bug,
              status: 'resolved',
              allowedActions: ['close', 'reactivate'],
              resolution: 'fixed',
            },
          ],
          total: 1,
        })
      return page(url, init, 'data')
    })
    const wrapper = await mountApp(
      '/projects/shop/bugs?open=1&status=active&offset=20&version=v1.0',
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(calls.some((u) => /\/(members|versions|requirements)$/.test(u.pathname))).toBe(false)
    await check(wrapper)
    await wrapper
      .findAll('[role="tab"]')
      .find((b) => b.text() === '待复核')!
      .trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="verify-bug"]').exists()).toBe(true))
    expect(wrapper.find('tbody input:checked').exists()).toBe(false)
    const target = calls.find((u) => u.searchParams.get('status') === 'resolved')!
    expect(target.searchParams.get('version')).toBe('v1.0')
    expect(target.searchParams.has('open')).toBe(false)
    expect(target.searchParams.has('offset')).toBe(false)
    await wrapper.get('[data-testid="verify-bug"]').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('BUG-1')
    expect(calls.some((u) => u.pathname.endsWith('/close'))).toBe(false)
    await wrapper.get('.overlay-foot .bg-danger').trigger('click')
    await vi.waitFor(() =>
      expect(calls.some((u) => u.pathname.endsWith('/BUG-1/close'))).toBe(true),
    )
    wrapper.unmount()
  })
  it('only offers actions common to the checked rows', async () => {
    const resolved = {
      ...bug,
      id: '00000000-0000-0000-0000-0000000000b2',
      code: 'BUG-2',
      status: 'resolved',
      allowedActions: ['close', 'reactivate'],
      resolution: 'fixed',
      fixedVersion: 'v1.0',
    }
    stubFetch((url, init) =>
      url.pathname.endsWith('/bugs')
        ? json({ items: [bug, resolved], total: 2 })
        : page(url, init, 'data'),
    )
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('BUG-2'))
    await check(wrapper)
    expect(wrapper.text()).toContain('所选缺陷没有共同操作，请按状态分组选择。')
    expect(wrapper.text()).not.toContain('批量关闭')
    expect(wrapper.findAll('tbody input:checked')).toHaveLength(2)
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '取消选择')!
      .trigger('click')
    expect(wrapper.find('tbody input:checked').exists()).toBe(false)
    await wrapper.get('input[aria-label="BUG-2"]').setValue(true)
    expect(wrapper.get('thead input').element).toHaveProperty('indeterminate', true)
    expect(wrapper.text()).toContain('批量激活')
    expect(wrapper.text()).not.toContain('批量编辑')
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '批量关闭')!
      .trigger('click')
    const review = wrapper.get('[role="dialog"]')
    expect(review.text()).toContain('BUG-2')
    expect(review.text()).not.toContain('BUG-1')
    expect(review.text()).toContain('v1.0')
    wrapper.unmount()
  })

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
    expect(wrapper.get('.ledger-row .primary a').text()).toBe('打不开')
    expect(wrapper.text()).toContain('致命')

    await wrapper.get('[data-testid="filter-status"]').setValue('active')
    await flushPromises()
    const search = wrapper.get('[data-testid="bug-search"]')
    expect(search.attributes('placeholder')).toBe('搜索编号、标题或描述')
    expect(search.attributes('aria-label')).toBe('搜索编号、标题或描述')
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
    expect(wrapper.get('th[aria-sort="descending"]').text()).toContain('创建日期')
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

  it('sorts the filtered ledger by status and creation time from page one', async () => {
    const queries: URLSearchParams[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/bugs')) queries.push(url.searchParams)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs?open=1&priority=2&offset=20')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(queries.at(-1)?.get('sort')).toBe('created')
    expect(queries.at(-1)?.get('order')).toBe('desc')
    for (const [label, sort, order] of [
      ['状态', 'status', 'asc'],
      ['状态', 'status', 'desc'],
      ['创建日期', 'created', 'desc'],
      ['创建日期', 'created', 'asc'],
    ] as const) {
      await wrapper
        .findAll('th button')
        .find((b) => b.text() === label)!
        .trigger('click')
      await vi.waitFor(() => {
        expect(queries.at(-1)?.get('sort')).toBe(sort)
        expect(queries.at(-1)?.get('order')).toBe(order)
        const direction = order === 'asc' ? 'ascending' : 'descending'
        expect(wrapper.get(`th[aria-sort="${direction}"] button`).text()).toBe(label)
      })
      expect(queries.at(-1)?.get('open')).toBe('true')
      expect(queries.at(-1)?.get('priority')).toBe('2')
      expect(queries.at(-1)?.has('offset')).toBe(false)
    }
    wrapper.unmount()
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
    const next = '[data-testid="list-pager"] [aria-label="下一页"]'
    expect(
      wrapper.get('[data-testid="list-pager"] [aria-label="上一页"]').attributes('disabled'),
    ).toBeDefined()
    await wrapper.get(next).trigger('click')
    await flushPromises()
    await wrapper.get(next).trigger('click')
    await flushPromises()
    const last = wrapper.get('[data-testid="list-pager"]')
    expect(last.text()).toContain('第 3 / 3 页')
    expect(wrapper.get(next).attributes('disabled')).toBeDefined()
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

  it('loads requirement choices on demand and retries only unfinished files, not the saved bug', async () => {
    const requests: string[] = []
    const bugs: string[] = []
    const files: string[] = []
    const refreshes: number[] = []
    stubFetch((url, init) => {
      if (url.searchParams.get('ledger') === 'true') refreshes.push(files.length)
      if (url.pathname.endsWith('/requirements')) {
        requests.push(url.search)
        if (!url.searchParams.has('q')) return json({ items: [], total: 30 })
        return json({ items: [{ id: 'r', code: 'REQ-008', name: '用户登录' }], total: 1 })
      }
      if (url.pathname.endsWith('/bugs') && init?.method === 'POST') bugs.push(String(init.body))
      if (url.pathname.endsWith('/attachments') && init?.body instanceof FormData) {
        const file = init.body.get('file')
        if (file instanceof File) files.push(file.name)
        if (files.length === 2) return json({ error: { code: 'INTERNAL', message: 'fail' } }, 500)
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    expect(requests).toHaveLength(0)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '提缺陷')!
      .trigger('click')
    await wrapper.get('#bug-title').setValue('   ')
    await wrapper.get('#intake-form').trigger('submit')
    expect(bugs).toHaveLength(0)
    await wrapper.get('#bug-title').setValue('登录后白屏')
    await vi.waitFor(() => expect(wrapper.find('#bug-steps').exists()).toBe(true))
    await wrapper.get('[aria-label="Markdown 源码"]').trigger('click')
    await wrapper.get('#bug-steps-source').setValue('点击登录')
    await wrapper.get('#bug-expected').setValue('进入首页')
    await wrapper.get('#bug-actual').setValue('页面空白')
    expect(wrapper.get('#bug-severity input:checked').attributes('value')).toBe('3')
    await wrapper.get('#bug-severity input[value="2"]').setValue()
    await wrapper.get('#bug-priority input[value="1"]').setValue()
    const expand = wrapper.get('[aria-label="放大编辑区"]')
    await expand.trigger('click')
    expect(wrapper.get('.editor-panel').classes()).toContain('editor-expanded')
    expect(wrapper.get('#bug-title').element).toHaveProperty('value', '登录后白屏')
    await wrapper.get('[aria-label="还原编辑区"]').trigger('click')
    expect(wrapper.get('.editor-panel').classes()).not.toContain('editor-expanded')
    expect(wrapper.text()).toContain('阻止')
    await vi.waitFor(() => expect(wrapper.text()).toContain('显示前 20 条'))
    const search = wrapper.get('input[name="requirement-search"]')
    await search.setValue('登录')
    await search.trigger('keydown.enter')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-008'))
    expect(new URLSearchParams(requests[1]).get('q')).toBe('登录')
    expect(requests[0]).toContain('limit=20')
    await wrapper.get('#bug-requirement').setValue('REQ-008')
    const pasted = ['a.png', 'b.png', 'extra.png'].map(
      (name) => new File(['img'], name, { type: 'image/png' }),
    )
    await wrapper.get('#bug-actual').trigger('paste', { clipboardData: { files: pasted } })
    await wrapper.get('[data-testid="unstage-file"]').trigger('click')
    await wrapper.get('[data-testid="bug-save"]').trigger('click')
    await vi.waitFor(() => expect(files).toEqual(['b.png', 'extra.png']))
    expect(wrapper.text()).toContain('附件未上传')
    expect(JSON.parse(bugs[0]!)).toMatchObject({
      requirement: 'REQ-008',
      priority: 1,
      severity: 2,
      steps: expect.stringMatching(/重现步骤.*点击登录.*预期结果.*进入首页.*实际结果.*页面空白/s),
    })
    await wrapper.get('[data-testid="retry-files"]').trigger('click')
    await flushPromises()
    expect(bugs).toHaveLength(1)
    expect(files).toEqual(['b.png', 'extra.png', 'extra.png'])
    expect(refreshes).toEqual([0, 2, 3])
    expect(wrapper.text()).toContain('打开详情')
    wrapper.unmount()
  })

  it('keeps the report after a failed save and carries only context into another bug', async () => {
    const posts: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/bugs') && init?.method === 'POST') {
        posts.push(String(init.body))
        if (posts.length === 1) return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs?version=v1.0&requirement=REQ-009')
    await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '提缺陷')!
      .trigger('click')
    await wrapper.get('#bug-title').setValue('金额不匹配')
    await wrapper.get('#bug-actual').setValue('金额为零')
    await wrapper.get('#bug-environment').setValue('平板')
    await vi.waitFor(() => expect(wrapper.get('#bug-assignee').text()).toContain('开发'))
    await wrapper.get('#bug-assignee').setValue(member.id)
    await wrapper.get('#intake-again').setValue(true)
    await wrapper.get('#intake-form').trigger('submit')
    await vi.waitFor(() => expect(wrapper.text()).toContain('服务暂时不可用'))
    expect(wrapper.get('#bug-title').element).toHaveProperty('value', '金额不匹配')
    await wrapper.get('#intake-form').trigger('submit')
    await flushPromises()
    expect(JSON.parse(posts[1]!)).toMatchObject({
      userId: member.userId,
      version: 'v1.0',
      requirement: 'REQ-009',
    })
    for (const id of ['title', 'actual', 'assignee'])
      expect(wrapper.get(`#bug-${id}`).element).toHaveProperty('value', '')
    expect(wrapper.get('#bug-environment').element).toHaveProperty('value', '平板')
    expect(wrapper.get('#bug-requirement').element).toHaveProperty('value', 'REQ-009')
    wrapper.unmount()
  })

  it('shows the creator and local creation date without opening the bug', async () => {
    const items = [
      { ...bug, assigneeName: '开发', createdAt: new Date(2026, 9, 1, 8, 30).toISOString() },
      {
        ...bug,
        id: 'ai',
        code: 'BUG-2',
        reporterKind: 'agent',
        reporterName: '巡检',
        reporterOwner: 'Lin',
      },
      { ...bug, id: 'other', code: 'BUG-3', reporterName: '' },
    ]
    stubFetch((url, init) =>
      url.pathname.endsWith('/bugs')
        ? json({ items, total: items.length })
        : page(url, init, 'data'),
    )
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.findAll('.ledger-row')).toHaveLength(3))
    const table = wrapper.get('.bug-table')
    expect(table.get('thead').text()).toContain('创建人')
    expect(table.get('thead').text()).toContain('创建日期')
    const [first, ai, other] = table.findAll('.ledger-row')
    expect(first!.get('.bug-creator').text()).toBe('Ada')
    expect(first!.get('.bug-owner').text()).toBe('开发')
    expect(first!.get('time').attributes('datetime')).toBe(items[0]!.createdAt)
    expect(first!.get('time').text()).toBe('2026-10-01')
    expect(first!.get('time').attributes('title')).toBe('2026-10-01 08:30')
    expect(ai!.get('.bug-creator').text()).toBe('AI（巡检·Lin）')
    expect(other!.get('.bug-creator').text()).toBe('—')
    wrapper.unmount()
  })

  it('keeps image markup out of the description and shows screenshots in their own column', async () => {
    const id = '00000000-0000-0000-0000-0000000000f1'
    const image = '![订单截图.png](/api/projects/shop/attachments/' + id + ')'
    const items = [
      { ...bug, steps: image, imageIds: [id], attachmentCount: 1 },
      {
        ...bug,
        id: 'mixed',
        code: 'BUG-2',
        steps: '点击保存\n' + image + '\n![图](#img-1234567890abcdef12345678)\n[订单](issues/1)',
        imageIds: [id, 'second'],
        attachmentCount: 3,
      },
      { ...bug, id: 'plain', code: 'BUG-3', attachmentCount: 1 },
    ]
    stubFetch((url, init) =>
      url.pathname.endsWith('/bugs')
        ? json({ items, total: items.length })
        : page(url, init, 'data'),
    )
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.findAll('.ledger-row')).toHaveLength(3))
    const table = wrapper.get('.bug-table')
    const [only, mixed, plain] = table.findAll('.ledger-row')
    expect(only!.get('.primary').text()).toBe(bug.title)
    expect(mixed!.get('.primary').text()).toContain('点击保存')
    expect(mixed!.get('.primary').text()).toContain('[订单](issues/1)')
    expect(table.text()).not.toMatch(/!\[|\/attachments\/|#img-/)
    expect(table.get('th.primary + th').text()).toBe('图片')
    expect(only!.get('.primary + td img').attributes('src')).toBe(
      '/api/projects/shop/attachments/' + id + '?thumbnail=true',
    )
    expect(mixed!.findAll('.primary + td img')).toHaveLength(2)
    expect(mixed!.get('[data-testid="bug-files"]').text()).toBe('3')
    expect(plain!.get('.primary + td').text()).toBe('—')
    expect(plain!.get('[data-testid="bug-files"]').text()).toBe('1')
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '展开全部描述')!
      .trigger('click')
    await only!.get('[data-testid="expand-bug"]').trigger('click')
    expect(table.text()).not.toMatch(/!\[|\/attachments\/|#img-/)
    expect(table.get('td[colspan]').attributes('colspan')).toBe(String(table.findAll('th').length))
    wrapper.unmount()
  })

  it('keeps a failed inline edit, protects the displayed revision and preserves all links', async () => {
    const edits: string[] = []
    const calls: URL[] = []
    const linked = {
      ...bug,
      version: 'v1.0',
      task: 'REQ-002/T1',
      requirement: 'REQ-002',
      latestComment: '复核失败',
      attachmentCount: 2,
      steps: '**Actual result**\n\n白屏 <b>text</b>',
    }
    stubFetch((url, init) => {
      calls.push(url)
      if (url.pathname.endsWith('/bugs'))
        return json({
          items: [edits.length >= 2 ? { ...linked, rowVersion: 2 } : linked],
          total: 1,
        })
      if (init?.method === 'PATCH') {
        edits.push(String(init.body))
        if (edits.length === 1) return json({ error: { code: 'INTERNAL', message: 'fail' } }, 500)
        return json({ error: { code: 'CONFLICT', message: 'stale' } }, 409)
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('复核失败'))
    expect(calls.some((u) => u.searchParams.get('ledger') === 'true')).toBe(true)
    expect(wrapper.text()).toContain('白屏 <b>text</b>')
    expect(wrapper.text()).not.toContain('Actual result')
    expect(wrapper.get('[data-testid="bug-files"]').text()).toBe('2')
    expect(calls.some((u) => /\/(comments|attachments)$/.test(u.pathname))).toBe(false)
    await wrapper.get('[data-testid="quick-edit"]').trigger('click')
    await wrapper.get('[data-testid="edit-priority"]').setValue('1')
    const form = wrapper.get('[data-testid="bug-quick-edit"]')
    await form.trigger('submit')
    await vi.waitFor(() => expect(form.text()).toContain('服务暂时不可用'))
    expect(form.get('select[data-testid="edit-priority"]').element).toHaveProperty('value', '1')
    expect(JSON.parse(edits[0]!)).toMatchObject({
      title: bug.title,
      kind: bug.kind,
      steps: linked.steps,
      version: 'v1.0',
      task: linked.task,
      requirement: linked.requirement,
      rowVersion: 1,
      priority: 1,
      severity: 1,
    })
    await form.trigger('submit')
    await vi.waitFor(() => expect(form.text()).toContain('被别人改过'))
    await vi.waitFor(() =>
      expect(form.get('button[type="submit"]').attributes('disabled')).toBeDefined(),
    )
    await form.trigger('submit')
    expect(edits).toHaveLength(2)
    wrapper.unmount()
  })

  it.each([{ myRole: 'guest' }, { status: 'paused' }, { status: 'closed' }])(
    'keeps the ledger read-only for %o',
    async (restriction) => {
      stubFetch((url, init) =>
        url.pathname === '/api/projects/shop'
          ? json({ ...project, ...restriction })
          : page(url, init, 'data'),
      )
      const wrapper = await mountApp('/projects/shop/bugs')
      await vi.waitFor(() => expect(wrapper.text()).toContain('打不开'))
      await wrapper.get('[data-testid="expand-bug"]').trigger('click')
      await vi.waitFor(() =>
        expect(wrapper.find('[data-testid="comments-empty"]').exists()).toBe(true),
      )
      expect(
        wrapper
          .find(
            'tbody input[type=checkbox], [data-testid="quick-edit"],[data-testid="comment-body"],[data-testid="attachment-field"]',
          )
          .exists(),
      ).toBe(false)
      expect(wrapper.get('tbody').text()).not.toContain('指派')
      const table = wrapper.get('.bug-table')
      expect(table.get('td[colspan]').attributes('colspan')).toBe(
        String(table.findAll('th').length),
      )
      wrapper.unmount()
    },
  )

  it('does not invite a guest to report a bug', async () => {
    stubFetch((url, init) =>
      url.pathname === '/api/projects/shop'
        ? json({ ...project, myRole: 'guest' })
        : page(url, init, 'empty'),
    )
    const wrapper = await mountApp('/projects/shop/bugs')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没有缺陷。'))
    expect(wrapper.text()).not.toContain('提缺陷')
    wrapper.unmount()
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

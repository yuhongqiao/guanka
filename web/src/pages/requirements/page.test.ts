import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'
import { showDateTime } from '@/lib/date'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const requirement = {
  id: '00000000-0000-0000-0000-000000000011',
  code: 'REQ-001',
  name: '退货',
  priority: 'high',
  docPath: '',
  version: 'v1.0',
  phases: [{ phase: 'requirement', status: 'in_progress', rowVersion: 1, allowedActions: [] }],
  body: '',
  acceptance: '',
  sortOrder: 0,
  source: '',
  raisedBy: '',
  confirmedBy: '',
  confirmVia: '',
  currentPhase: 'requirement',
  bodyLocked: false,
  taskCount: 2,
  bugs: { total: 3, unclosed: 1 },
  createdAt: '2026-11-28T00:00:00Z',
  updatedAt: '2026-11-28T01:00:00Z',
  children: [],
  revisions: [],
}

function page(url: URL, mode: 'empty' | 'data') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/requirements-export')) {
    return json({ filename: 'shop-requirements.csv', body: 'code,name\nREQ-001,退货\n' })
  }
  if (url.pathname.endsWith('/requirements')) {
    const items = mode === 'data' ? [requirement] : []
    return json({ items, total: items.length })
  }
  if (url.pathname.endsWith('/versions')) return json({ items: [], total: 0 })
  if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
  return json({ items: [], total: 0 })
}

describe('requirements page', () => {
  it('keeps status, search and archive views independent of pagination and editing', async () => {
    const requests: URLSearchParams[] = []
    stubFetch((url) => {
      if (url.pathname.endsWith('/requirements')) {
        requests.push(url.searchParams)
        return json({
          items: [
            {
              ...requirement,
              closedAt: requirement.updatedAt,
              allowedActions: ['reopen', 'delete'],
              rowVersion: 3,
            },
          ],
          total: 21,
        })
      }
      return page(url, 'data')
    })
    const w = await mountApp(
      '/projects/shop/requirements?q=退款&status=in_progress&state=closed&offset=20',
    )
    await vi.waitFor(() => w.get('button[aria-label="重开需求 REQ-001"]'))
    expect(w.find('[data-testid="quick-edit"]').exists()).toBe(false)
    expect(w.find('[data-testid="report-bug"]').exists()).toBe(false)
    expect(w.find('input[type="checkbox"]').exists()).toBe(false)
    await w.get('select[name="status"]').setValue('blocked')
    await vi.waitFor(() => expect(requests.at(-1)?.get('status')).toBe('blocked'))
    expect(requests.at(-1)?.has('offset')).toBe(false)
    expect(requests.at(-1)?.get('q')).toBe('退款')
    expect(requests.at(-1)?.get('state')).toBe('closed')
    w.unmount()
  })

  it('does not offer trash or closure to a developer without management access', async () => {
    stubFetch((url) =>
      url.pathname === '/api/projects/shop'
        ? json({ ...project, myRole: 'developer' })
        : page(url, 'data'),
    )
    const w = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => w.get('[data-testid="quick-edit"]'))
    expect(w.text()).not.toContain('回收站')
    expect(w.find('[aria-label="删除需求 REQ-001"]').exists()).toBe(false)
    expect(w.find('[aria-label="关闭需求 REQ-001"]').exists()).toBe(false)
    w.unmount()
  })

  it('sorts before paging, shows both dates and exports in the selected order', async () => {
    const requests: URLSearchParams[] = []
    let exported: URLSearchParams | undefined
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:requirements')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    stubFetch((url) => {
      if (url.pathname.endsWith('/requirements-export')) exported = url.searchParams
      if (url.pathname.endsWith('/requirements') && url.searchParams.has('overview')) {
        requests.push(url.searchParams)
        return json({ items: [requirement], total: 21 })
      }
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements?q=退&offset=20')
    await vi.waitFor(() => expect(w.text()).toContain('REQ-001'))
    expect(Object.fromEntries(requests[0]!)).toMatchObject({
      q: '退',
      offset: '20',
      sort: 'created',
      order: 'desc',
    })
    const created = w.findAll('th').find((th) => th.text() === '创建时间')!
    expect(created.attributes('aria-sort')).toBe('descending')
    expect(w.get('time').attributes('title')).toBe(showDateTime(requirement.createdAt))
    expect(w.get('time').text()).toContain(showDateTime(requirement.createdAt).slice(11))
    expect(w.findAll('th').some((th) => th.text() === '更新时间')).toBe(true)
    await created.get('button').trigger('click')
    await vi.waitFor(() => expect(requests.at(-1)?.get('order')).toBe('asc'))
    expect(requests.at(-1)?.has('offset')).toBe(false)
    await w
      .findAll('button')
      .find((button) => button.text() === '导出 CSV')!
      .trigger('click')
    await vi.waitFor(() => expect(exported?.get('sort')).toBe('created'))
    expect(exported?.get('order')).toBe('asc')
    expect(exported?.get('q')).toBe('退')
    expect(exported?.has('limit')).toBe(false)
    w.unmount()
  })

  it('asks which version to use and protects reviewed scope during fast iteration', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'tester' })
      if (url.pathname.endsWith('/versions'))
        return json({
          items: [
            { id: '1', code: 'v1', status: 'open', requirementPassed: true },
            { id: '2', code: 'v2', status: 'open' },
            { id: '3', code: 'v3', status: 'closed' },
          ],
          total: 3,
        })
      if (url.pathname.endsWith('/requirements'))
        return json({
          items: [
            {
              ...requirement,
              version: '',
              rowVersion: 1,
              quickTarget: 'development',
            },
          ],
          total: 1,
        })
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => w.get('[data-testid="quick-phase"]'))
    await w.get('[data-testid="quick-phase"]').trigger('click')
    const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('请选择开放版本'))
    const select = dialog().querySelector('select')!
    expect(select.value).toBe('')
    expect(dialog().textContent).not.toContain('v3')
    const choose = async (code: string) => {
      select.value = code
      select.dispatchEvent(new Event('change'))
      await flushPromises()
    }
    await choose('v1')
    expect(dialog().textContent).toContain('由项目经理追加需求')
    await choose('v2')
    expect(dialog().textContent).not.toContain('由项目经理追加需求')
    expect(dialog().querySelector('input')?.value).toContain('快速迭代')
    w.unmount()
  })

  it('offers QA handoff after development review without claiming the review was skipped', async () => {
    const submissions: unknown[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/quick-phase')) {
        submissions.push(JSON.parse(String(init?.body)))
        return json(requirement)
      }
      if (url.pathname.endsWith('/members'))
        return json({
          items: [{ ...me, userId: me.id, kind: 'human', status: 'active', role: 'tester' }],
          total: 1,
        })
      if (url.pathname.endsWith('/requirements'))
        return json({
          items: [
            {
              ...requirement,
              currentPhase: 'testing',
              quickTarget: 'testing',
              phases: [
                { phase: 'development', status: 'passed', allowedActions: [], rowVersion: 8 },
                {
                  phase: 'testing',
                  status: 'not_started',
                  allowedActions: ['start'],
                  rowVersion: 9,
                },
              ],
            },
          ],
          total: 1,
        })
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements')
    const quick = () => w.get('[data-testid="quick-phase"]')
    await vi.waitFor(() => expect(quick().attributes('disabled')).toBeUndefined())
    expect(quick().text()).toBe('提测')
    await quick().trigger('click')
    const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!
    expect(dialog.querySelector('input')?.value).toBe('提交测试')
    expect(dialog.textContent).not.toContain('跳过评审')
    Array.from(dialog.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === '提测')!
      .click()
    await vi.waitFor(() =>
      expect(submissions).toMatchObject([
        { reason: '提交测试', target: 'testing', team: { testerId: me.id } },
      ]),
    )
    w.unmount()
  })

  it('quick edits only changed fields, keeping the draft on failure and the list on success', async () => {
    const patches: unknown[] = []
    const path = '/projects/shop/requirements?q=退&sort=priority&order=desc'
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/requirements/REQ-001') && init?.method === 'PATCH') {
        patches.push(JSON.parse(String(init.body)))
        if (patches.length === 1) return json({ error: { code: 'FORBIDDEN' } }, 403)
        return json(requirement)
      }
      if (url.pathname.endsWith('/requirements')) {
        return json({ items: [{ ...requirement, ownerId: me.id, bodyLocked: true }], total: 1 })
      }
      if (url.pathname.endsWith('/members')) {
        return json({ items: [{ ...me, kind: 'human', userId: me.id }], total: 1 })
      }
      return page(url, 'data')
    })
    const w = await mountApp(path)
    await vi.waitFor(() => w.get('[data-testid="quick-edit"]'))
    await w.get('[data-testid="quick-edit"]').trigger('click')
    const edit = () => w.get('[data-testid="requirement-quick-edit"]')
    await edit().get('input').setValue('   ')
    expect(edit().get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await edit().get('input').setValue('  退货审核  ')
    await edit().get('select[name="owner"]').setValue('')
    await edit().trigger('submit')
    await vi.waitFor(() => edit().get('[role="alert"]'))
    expect(edit().get('input').element.value).toBe('  退货审核  ')
    await edit().get('select[name="priority"]').setValue('low')
    await Promise.all([edit().trigger('submit'), edit().trigger('submit')])
    await vi.waitFor(() =>
      expect(w.find('[data-testid="requirement-quick-edit"]').exists()).toBe(false),
    )
    expect(patches).toEqual([
      { name: '退货审核', ownerId: '' },
      { name: '退货审核', priority: 'low', ownerId: '' },
    ])
    expect(w.vm.$route.fullPath).toBe(path)
    w.unmount()
  })

  it('keeps row moves and starts independent of other selected requirements', async () => {
    const bodies: unknown[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST') {
        bodies.push([url.pathname, JSON.parse(String(init.body))])
        return json(requirement)
      }
      if (url.pathname.endsWith('/requirements')) {
        const next = {
          ...requirement,
          code: 'REQ-002',
          id: 'second',
          currentPhase: 'testing',
          phases: [
            { phase: 'testing', status: 'not_started', allowedActions: ['start'], rowVersion: 9 },
          ],
        }
        return json({ items: [requirement, next], total: 2 })
      }
      if (url.pathname.endsWith('/versions'))
        return json({
          items: [
            { id: 'one', code: 'v1.0', status: 'open', requirementPassed: true },
            { id: 'two', code: 'v2.0', status: 'open' },
          ],
          total: 2,
        })
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => w.get('[data-testid="start-phase"]'))
    expect(w.findAll('[data-testid="start-phase"]')).toHaveLength(1)
    await w.get('input[aria-label="REQ-001"]').setValue(true)
    await w.get('[data-testid="start-phase"]').trigger('click')
    await vi.waitFor(() => expect(bodies).toHaveLength(1))
    await w.findAll('[data-testid="move-requirement"]')[1]!.trigger('click')
    await vi.waitFor(() => w.get('#move-version'))
    await w.get('#move-version').setValue('v2.0')
    await w.get('#move-requirements').trigger('submit')
    expect(bodies).toHaveLength(1)
    await w.get('#move-reason').setValue('调整排期')
    await w.get('#move-requirements').trigger('submit')
    await vi.waitFor(() => expect(bodies).toHaveLength(2))
    expect(bodies).toEqual([
      ['/api/projects/shop/requirements/REQ-002/phases/testing/start', { rowVersion: 9 }],
      [
        '/api/projects/shop/requirements/batch-move',
        { codes: ['REQ-002'], version: 'v2.0', reason: '调整排期' },
      ],
    ])
    expect(w.get('input[aria-label="REQ-001"]').element).toHaveProperty('checked', true)
    w.unmount()
  })

  it('keeps the draft when switching modes and saves a validated prototype with notes', async () => {
    let body = ''
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        body = JSON.parse(String(init.body)).body
        return json(requirement)
      }
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(w.text()).toContain('REQ-001'))
    await w
      .findAll('button')
      .find((b) => b.text() === '登记需求')!
      .trigger('click')
    await w.get('#req-name').setValue('退货流程')
    await vi.waitFor(() => w.get('.body-editor'))
    await w.get('.body-editor [aria-label="Markdown 源码"]').trigger('click')
    await w.get('#req-source-body').setValue('只核对退款确认')
    const mode = (s: string) =>
      w
        .findAll('button')
        .find((b) => b.text() === s)!
        .trigger('click')
    await mode('原型链接')
    await w.get('#req-prototype').setValue('javascript:alert(1)')
    await w.get('#intake-form').trigger('submit')
    expect(body).toBe('')
    await w.get('#req-prototype').setValue('https://example.com/view?a=1&b=2')
    await mode('需求描述')
    await mode('原型链接')
    expect(w.get('#req-prototype').element).toHaveProperty(
      'value',
      'https://example.com/view?a=1&b=2',
    )
    await w.get('#intake-again').setValue(true)
    await w.get('#intake-form').trigger('submit')
    await flushPromises()
    expect(body).toBe('[原型](<https://example.com/view?a=1&b=2> "prototype")\n\n只核对退款确认')
    w.unmount()
  })
  it('puts the search in the address and the request', async () => {
    stubFetch((url) => page(url, 'data'))
    const wrapper = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    await wrapper.get('input[name="q"]').setValue('退货')
    await vi.waitFor(() => {
      const hit = vi.mocked(fetch).mock.calls.some((call) => {
        const url = String(call[0] instanceof Request ? call[0].url : call[0])
        return url.includes('/requirements?') && url.includes('q=')
      })
      expect(hit).toBe(true)
    })
    wrapper.unmount()
  })

  it.each([
    ['guest', 'active', false],
    ['business', 'active', true],
    ['product', 'active', true],
    ['tester', 'paused', false],
    ['manager', 'closed', false],
  ] as const)(
    'shows linked counts for %s in a %s project and respects reporting rights',
    async (myRole, status, allowed) => {
      const calls: URL[] = []
      stubFetch((url) => {
        calls.push(url)
        if (url.pathname === '/api/projects/shop') return json({ ...project, myRole, status })
        return page(url, 'data')
      })
      const wrapper = await mountApp('/projects/shop/requirements')
      await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
      const link = wrapper.get('[data-testid="linked-bugs"]')
      expect(link.attributes('aria-label')).toContain('未关闭 1，共 3')
      expect(link.attributes('href')).toBe('/projects/shop/bugs?requirement=REQ-001')
      expect(wrapper.find('[data-testid="report-bug"]').exists()).toBe(allowed)
      const writable = allowed && myRole !== 'business'
      expect(wrapper.find('[data-testid="quick-edit"]').exists()).toBe(writable)
      expect(wrapper.find('[data-testid="move-requirement"]').exists()).toBe(writable)
      expect(wrapper.find('input[aria-label="REQ-001"]').exists()).toBe(writable)
      expect(calls.some((url) => url.searchParams.get('overview') === 'true')).toBe(true)
      const bugCalls = calls.filter((url) => url.pathname.endsWith('/bugs'))
      expect(bugCalls.map((url) => url.searchParams.get('assignee'))).toEqual(['me'])
      wrapper.unmount()
    },
  )

  it('lists requirements and downloads the csv', async () => {
    stubFetch((url) => page(url, 'empty'))
    const empty = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() =>
      expect(empty.text()).toContain('还没有需求。登记一条，它就会出现在这里。'),
    )
    empty.unmount()

    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:requirements')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    stubFetch((url) => page(url, 'data'))
    const data = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(data.text()).toContain('REQ-001'))
    expect(data.text()).toContain('退货')
    const exportButton = data.findAll('button').find((button) => button.text() === '导出 CSV')
    await exportButton?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    const exported = fetchMock.mock.calls.some((call) => {
      const url = String(call[0] instanceof Request ? call[0].url : call[0])
      return url.includes('requirements-export')
    })
    expect(exported).toBe(true)
  })

  it('previews dropped images locally, keeps same-name files apart and releases previews', async () => {
    const create = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValueOnce('blob:one')
      .mockReturnValueOnce('blob:two')
    const release = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined)
    const uploads: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST')
        return json(requirement)
      if (init?.body instanceof FormData) uploads.push(String(init.body.get('objectId')))
      return page(url, 'data')
    })
    const wrapper = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const open = wrapper.findAll('button').find((button) => button.text() === '登记需求')!
    await open.trigger('click')
    const files = ['one', 'two'].map((text) => new File([text], 'image.png', { type: 'image/png' }))
    await wrapper.get('#req-name').trigger('drop', { dataTransfer: { types: ['Files'], files } })
    const images = () => wrapper.findAll('#intake-form img').map((img) => img.attributes('src'))
    expect(images()).toEqual(['blob:one', 'blob:two'])
    expect(uploads).toEqual([])
    await wrapper.get('[data-testid="unstage-file"]').trigger('click')
    expect(images()).toEqual(['blob:two'])
    expect(release).toHaveBeenCalledWith('blob:one')
    expect(release).not.toHaveBeenCalledWith('blob:two')
    await wrapper.get('.sheet-panel .icon-close').trigger('click')
    expect(release).toHaveBeenCalledWith('blob:two')
    create.mockReturnValue('blob:restored')
    await open.trigger('click')
    expect(images()).toEqual(['blob:restored'])
    await wrapper.get('#req-name').setValue('退货')
    await wrapper.get('[data-testid="req-save"]').trigger('click')
    await flushPromises()
    expect(uploads).toEqual([requirement.id])
    expect(release).toHaveBeenCalledWith('blob:restored')
    wrapper.unmount()
  })

  it('keeps a local draft and registers the full requirement once without reloading project metadata', async () => {
    const bodies: string[] = []
    let reads = 0
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/members') || url.pathname.endsWith('/versions')) reads++
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        bodies.push(String(init.body))
        return json(requirement)
      }
      return page(url, 'data')
    })
    const wrapper = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const open = wrapper.findAll('button').find((button) => button.text() === '登记需求')!
    await open.trigger('click')
    expect(wrapper.get('#req-source').element).toHaveProperty('value', 'internal')
    expect(wrapper.get('#req-raised').element).toHaveProperty('value', me.name)
    await wrapper.get('#req-source').setValue('customer')
    expect(wrapper.get('#req-raised').element).toHaveProperty('value', '')
    await wrapper.get('#req-name').setValue('  自助退货  ')
    await vi.waitFor(() => wrapper.get('.body-editor'))
    await wrapper.get('.body-editor [aria-label="Markdown 源码"]').trigger('click')
    await wrapper.get('#req-source-body').setValue('用户在订单中申请退货')
    await wrapper.get('#req-acceptance').setValue('显示退货入口\n生成退货单')
    await wrapper.get('#req-source').setValue('meeting')
    await wrapper.get('#req-raised').setValue('小林')
    await wrapper.get('#req-points').setValue('2.5')
    await wrapper.get('.sheet-panel .icon-close').trigger('click')
    await open.trigger('click')
    expect(wrapper.get('#req-name').element).toHaveProperty('value', '  自助退货  ')
    const before = reads
    await wrapper.get('#intake-again').setValue(true)
    const form = wrapper.get('#intake-form')
    await Promise.all([form.trigger('submit'), form.trigger('submit')])
    await flushPromises()
    expect(bodies).toHaveLength(1)
    expect(JSON.parse(bodies[0]!)).toMatchObject({
      name: '自助退货',
      pool: true,
      body: '用户在订单中申请退货',
      acceptance: '显示退货入口\n生成退货单',
      source: 'meeting',
      raisedBy: '小林',
      storyPoints: 2.5,
    })
    expect(wrapper.get('#req-name').element).toHaveProperty('value', '')
    expect(wrapper.get('#req-acceptance').element).toHaveProperty('value', '')
    expect(reads).toBe(before)
    wrapper.unmount()
  })

  it('keeps the choice separate from version codes and never submits an empty selection', async () => {
    const versions = [
      { id: 'first', code: 'v1', status: 'open', requirementPassed: true },
      { id: 'second', code: 'pool', status: 'open' },
      { id: 'old', code: 'v0', status: 'closed' },
    ]
    const bodies: Record<string, unknown>[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/versions'))
        return json({ items: versions, total: versions.length })
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        bodies.push(JSON.parse(String(init.body)))
        return json(requirement)
      }
      return page(url, 'data')
    })
    const w = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(w.text()).toContain('REQ-001'))
    const open = w.findAll('button').find((b) => b.text() === '登记需求')!
    await open.trigger('click')
    expect(w.find('#reg-version').exists()).toBe(false)
    await w.get('#req-name').setValue('退货')
    await w.get('#intake-again').setValue(true)
    const choose = (now: boolean) =>
      w.get('input[name="reg-version-schedule"][value="' + now + '"]').setValue(true)
    await choose(true)
    expect(w.findAll('#reg-version option:not(:disabled)').map((o) => o.text())).toEqual([
      'v1',
      'pool',
    ])
    await w.get('#intake-form').trigger('submit')
    expect(bodies).toHaveLength(0)
    await w.get('#reg-version').setValue('v1')
    await w.get('[data-testid="join-choice"] input').setValue(true)
    await w.get('#join-reason').setValue('追加原因')
    await choose(false)
    expect(w.find('#join-reason').exists()).toBe(false)
    await w.get('#intake-form').trigger('submit')
    await flushPromises()
    expect(bodies[0]).toMatchObject({ pool: true })
    for (const key of ['version', 'reason', 'join']) expect(bodies[0]).not.toHaveProperty(key)
    expect(w.find('#reg-version').exists()).toBe(false)
    await choose(true)
    await w.get('#reg-version').setValue('v1')
    expect(w.find('#join-reason').exists()).toBe(false)
    await w.get('#reg-version').setValue('pool')
    await w.get('#req-name').setValue('换货')
    await w.get('#intake-form').trigger('submit')
    await flushPromises()
    expect(bodies[1]).toMatchObject({ version: 'pool' })
    expect(bodies[1]).not.toHaveProperty('pool')
    expect(w.get('#reg-version').element).toHaveProperty('value', 'pool')
    w.unmount()
  })

  it('honors the filtered version and keeps an explicit deferral when reopening a draft', async () => {
    stubFetch((url) =>
      url.pathname.endsWith('/versions')
        ? json({
            items: [
              { id: 'first', code: 'v1', status: 'open' },
              { id: 'second', code: 'v2', status: 'open' },
            ],
            total: 2,
          })
        : page(url, 'data'),
    )
    const w = await mountApp('/projects/shop/requirements?version=v2')
    await vi.waitFor(() => expect(w.text()).toContain('REQ-001'))
    const open = w.findAll('button').find((b) => b.text() === '登记需求')!
    await open.trigger('click')
    await vi.waitFor(() => expect(w.get('#reg-version').element).toHaveProperty('value', 'v2'))
    await w.get('input[name="reg-version-schedule"][value="false"]').setValue(true)
    await w.get('.sheet-panel .icon-close').trigger('click')
    await open.trigger('click')
    expect(w.find('#reg-version').exists()).toBe(false)
    expect(w.get('#intake-form').text()).toContain('待排期')
    w.unmount()
  })

  it('requires a join choice, a move reason, and reports a phase that did not start', async () => {
    const bodies: { path: string; body: string }[] = []
    const openVersion = {
      id: 'v1',
      code: 'v1.0',
      scope: '',
      status: 'open',
      phases: [],
      requirementPassed: true,
    }
    stubFetch((url, init) => {
      if (init?.method === 'POST') {
        bodies.push({ path: url.pathname, body: typeof init.body === 'string' ? init.body : '' })
      }
      if (url.pathname.endsWith('/requirements/start-next')) {
        return json({
          started: [{ code: 'REQ-001' }],
          failed: [{ code: 'REQ-006', error: 'PHASE_ALREADY_STARTED', status: 'blocked' }],
        })
      }
      if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
        return json({ ...requirement, code: 'REQ-009', name: '换货' })
      }
      if (url.pathname.endsWith('/versions')) return json({ items: [openVersion], total: 1 })
      return page(url, 'data')
    })
    const wrapper = await mountApp('/projects/shop/requirements')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const register = wrapper.findAll('button').find((button) => button.text() === '登记需求')
    await register?.trigger('click')
    await vi.waitFor(() => wrapper.get('#req-name'))
    await wrapper.get('#req-name').setValue('换货')
    expect(wrapper.find('#reg-version').exists()).toBe(false)
    await wrapper.get('input[name="reg-version-schedule"][value="true"]').setValue(true)
    expect(wrapper.get('#reg-version').element).toHaveProperty('value', 'v1.0')
    await flushPromises()
    expect(wrapper.get('[data-testid="join-choice"]').find('input:checked').exists()).toBe(false)
    const submit = wrapper
      .findAll('button')
      .find((button) => button.text() === '登记需求' && button.attributes('type') === 'submit')
    expect(submit?.attributes('disabled')).toBeDefined()
    await wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(bodies.some((item) => item.body.includes('换货'))).toBe(false)
    const change = wrapper.get('[data-testid="join-choice"]').find('input[value="change"]')
    await change.setValue(true)
    await flushPromises()
    expect(wrapper.find('#join-reason').exists()).toBe(true)
    await wrapper.get('#join-reason').setValue('范围变了')
    await flushPromises()
    wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const created = JSON.parse(bodies.find((item) => item.body.includes('换货'))?.body ?? '{}') as {
      join?: string
      reason?: string
      version?: string
    }
    expect(created.join).toBe('change')
    expect(created.reason).toBe('范围变了')
    expect(created.version).toBe('v1.0')

    const box = wrapper.get('input[aria-label="REQ-001"]')
    await box.setValue(true)
    await flushPromises()
    const start = wrapper.findAll('button').find((button) => button.text() === '开始下一关')
    await start?.trigger('click')
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="start-next-failed"]').text()).toContain(
        'REQ-006：当前这一关已经开始（阻塞）',
      ),
    )
    expect(wrapper.get('[data-testid="start-next-failed"]').text()).not.toContain(
      'the current phase has already started',
    )

    const move = wrapper.findAll('button').find((button) => button.text() === '调整排期')
    await move?.trigger('click')
    await vi.waitFor(() => wrapper.get('#move-version'))
    expect(wrapper.find('#move-reason').exists()).toBe(true)
    const moveSubmit = wrapper
      .findAll('button')
      .find((button) => button.text() === '调整排期' && button.attributes('type') === 'submit')
    expect(moveSubmit?.attributes('disabled')).toBeDefined()
    await wrapper.get('#move-reason').setValue('先拿出去')
    await wrapper.get('#move-requirements').trigger('submit')
    expect(bodies.some((item) => item.path.endsWith('/batch-move'))).toBe(false)
    await wrapper.get('input[name="move-version-schedule"][value="false"]').setValue(true)
    expect(wrapper.find('#move-version').exists()).toBe(false)
    await wrapper.get('#move-requirements').trigger('submit')
    await flushPromises()
    const moved = JSON.parse(
      bodies.find((item) => item.path.endsWith('/batch-move'))?.body ?? '{}',
    ) as { reason?: string; codes?: string[] }
    expect(moved).not.toHaveProperty('version')
    expect(moved.reason).toBe('先拿出去')
    expect(moved.codes).toEqual(['REQ-001'])
    wrapper.unmount()
  })
})

import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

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
    await wrapper.get('#reg-version').setValue('v1.0')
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

    const move = wrapper.findAll('button').find((button) => button.text() === '移到版本')
    await move?.trigger('click')
    await vi.waitFor(() => wrapper.get('#move-version'))
    expect(wrapper.find('#move-reason').exists()).toBe(true)
    const moveSubmit = wrapper
      .findAll('button')
      .find((button) => button.text() === '移到版本' && button.attributes('type') === 'submit')
    expect(moveSubmit?.attributes('disabled')).toBeDefined()
    await wrapper.get('#move-reason').setValue('先拿出去')
    await flushPromises()
    wrapper
      .get('#move-version')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const moved = JSON.parse(
      bodies.find((item) => item.path.endsWith('/batch-move'))?.body ?? '{}',
    ) as { reason?: string; codes?: string[] }
    expect(moved.reason).toBe('先拿出去')
    expect(moved.codes).toEqual(['REQ-001'])
    wrapper.unmount()
  })
})

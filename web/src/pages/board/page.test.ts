import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const phases = [
  'in_progress',
  'not_started',
  'not_started',
  'not_started',
  'not_started',
  'not_started',
]
const version = {
  id: '00000000-0000-0000-0000-000000000020',
  code: 'v1.0',
  scope: '首版',
  status: 'open',
  phases: [],
}
const nextVersion = { ...version, id: '00000000-0000-0000-0000-000000000021', code: 'v1.1' }
const gates = ['requirement', 'prototype', 'design', 'development', 'testing', 'release'].map(
  (phase) => ({
    phase,
    status: phase === 'requirement' ? 'in_progress' : 'not_started',
    approvers: ['Ada'],
    plannedOn: '',
    passedOn: '',
  }),
)
const board = {
  version,
  versions: [version, nextVersion],
  currentPhase: 'requirement',
  gates,
  requirements: [
    {
      code: 'REQ-001',
      name: '退货',
      phases,
      taskDone: 0,
      taskTotal: 1,
      blocker: '',
    },
  ],
  blockers: [],
  repoBound: true,
  lintOpen: 2,
  dependencies: [
    {
      id: '00000000-0000-0000-0000-000000000070',
      name: '收款接口',
      party: '北境银行',
      kind: 'payment',
      status: 'waiting',
      needed: '测试商户号',
      agreedOn: '2000-01-01',
      overdue: true,
      overdueDays: 3,
    },
  ],
}

function page(url: URL, init: RequestInit | undefined, mode: 'empty' | 'data' | 'error' | 'hang') {
  if (url.pathname === '/api/auth/me') return json(me)
  if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
  if (url.pathname === '/api/projects/shop') return json(project)
  if (url.pathname.endsWith('/reviews') && init?.method === 'POST') {
    return json({ id: '00000000-0000-0000-0000-000000000030' })
  }
  if (url.pathname.endsWith('/reviews')) return json({ items: [], total: 2 })
  if (url.pathname.endsWith('/board')) {
    if (mode === 'hang') return new Promise<Response>(() => {})
    if (mode === 'error') return json({ error: { code: 'INTERNAL', message: 'boom' } }, 500)
    if (mode === 'empty') return json({ versions: [], gates: [], requirements: [], blockers: [] })
    return json(board)
  }
  if (url.pathname.endsWith('/requirements') && init?.method === 'POST') {
    return json({ ...board.requirements[0], code: 'REQ-002', name: '换货' })
  }
  if (/\/requirements\/REQ-/.test(url.pathname)) {
    return json({
      id: '00000000-0000-0000-0000-000000000012',
      code: 'REQ-002',
      name: '换货',
      priority: 'medium',
      version: 'v1.0',
      phases: [],
      body: '',
      bodyHtml: '',
      acceptance: '',
      children: [],
      revisions: [],
      currentPhase: 'requirement',
      bodyLocked: false,
    })
  }
  if (/\/reviews\/[0-9a-f-]+$/.test(url.pathname)) {
    return json({
      id: '00000000-0000-0000-0000-000000000030',
      version: 'v1.0',
      phase: 'requirement',
      status: 'pending',
      applicantName: 'Ada',
      applicantKind: 'human',
      ownerName: '',
      createdAt: '2026-11-30T00:00:00Z',
      allowedActions: [],
      issues: '',
      deadline: '',
      selfCheck: '',
      items: [],
      approvers: [],
      criteria: [],
    })
  }
  return json({ items: [], total: 0 })
}

function posted(init?: RequestInit) {
  return typeof init?.body === 'string' ? init.body : ''
}

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('guanka.locale')
  i18n.global.locale.value = 'zh-CN'
})

describe('board page', () => {
  it('shows loading, an empty version, an error, and a requirement', async () => {
    stubFetch((url, init) => page(url, init, 'hang'))
    const loading = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(loading.text()).toContain('加载中'))
    loading.unmount()

    stubFetch((url, init) => page(url, init, 'empty'))
    const empty = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(empty.text()).toContain('这个项目还没有打开的版本。'))
    expect(empty.text()).toContain('门店')
    expect(empty.text()).toContain('先建一个版本')
    expect(empty.find('a[href="/projects/shop/versions?create=1"]').text()).toContain('建版本')
    expect(empty.text()).not.toContain('规范问题')
    empty.unmount()

    stubFetch((url, init) => page(url, init, 'error'))
    const failed = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(failed.text()).toContain('服务暂时不可用'))
    expect(failed.text()).toContain('重试')
    failed.unmount()

    stubFetch((url, init) => page(url, init, 'data'))
    const data = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(data.text()).toContain('REQ-001'))
    expect(data.text()).toContain('退货')
    expect(data.get('[data-testid="gate-requirement"]').text()).toContain('需求')
    expect(data.text()).toContain('收款接口')
    expect(data.text()).toContain('等资料')
    expect(data.text()).toContain('逾期 3 天')
    expect(data.get('[data-testid="dep-overdue"]').classes()).toContain('text-danger')
    expect(
      data
        .find('a[href="/projects/shop/dependencies/00000000-0000-0000-0000-000000000070"]')
        .exists(),
    ).toBe(true)
    expect(data.get('[data-testid="pending-reviews"]').attributes('href')).toContain('mine=1')
    expect(data.text()).toContain('规范问题 2')
    expect(data.find('a[href="/projects/shop/docs"]').exists()).toBe(true)
    expect(data.text()).toContain('阻塞 0 · 另有外部依赖 1')
    i18n.global.locale.value = 'en'
    await vi.waitFor(() => expect(data.text()).toContain('Blockers 0 · Other dependencies 1'))
    i18n.global.locale.value = 'zh-CN'
    await flushPromises()
    localStorage.removeItem('guanka.locale')
    expect(data.find('a[href="/projects/shop/dependencies?open=1"]').exists()).toBe(true)
    expect(data.get('[data-testid="gate-requirement"]').find('[data-stamp="pass"]').exists()).toBe(
      false,
    )
    expect(
      data.get('[data-testid="cell-REQ-001-requirement"]').find('[data-stamp="pass"]').exists(),
    ).toBe(false)
    data.unmount()
  })

  it('shows a rejection on the board and in the request dialog', async () => {
    const rejected = {
      ...board,
      requirements: [
        {
          ...board.requirements[0],
          blocker: '等资料',
          noAcceptance: true,
          rejection: {
            reviewId: '00000000-0000-0000-0000-000000000030',
            phase: 'requirement',
            date: '2026-12-03',
            comments: ['李四：验收标准写不清'],
          },
        },
      ],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json(rejected)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="rejection-link"]').text()).toContain('需求关验收不通过'),
    )
    const link = wrapper.get('[data-testid="rejection-link"]')
    expect(link.attributes('href')).toBe(
      '/projects/shop/reviews/00000000-0000-0000-0000-000000000030',
    )
    expect(link.attributes('title')).toBe('李四：验收标准写不清')
    expect(link.element.parentElement?.textContent).toContain('等资料')
    const ask = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await ask?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('上次验收不通过（12-03）'))
    expect(wrapper.text()).toContain('李四：验收标准写不清')
    expect(wrapper.text()).toContain('看那次评审')
    expect(wrapper.get('[data-testid="no-acceptance"]').text()).toContain('没有验收标准')
    wrapper.unmount()

    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) {
        return json({
          ...rejected,
          currentPhase: 'design',
          requirements: [
            {
              ...rejected.requirements[0],
              phases: [
                'passed',
                'passed',
                'in_progress',
                'not_started',
                'not_started',
                'not_started',
              ],
            },
          ],
        })
      }
      return page(url, init, 'data')
    })
    const design = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(design.text()).toContain('REQ-001'))
    const askDesign = design.findAll('button').find((button) => button.text() === '申请验收')
    await askDesign?.trigger('click')
    await vi.waitFor(() =>
      expect(design.find('[data-testid="request-review"]').exists()).toBe(true),
    )
    expect(design.find('[data-testid="no-acceptance"]').exists()).toBe(false)
    design.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'developer' })
      if (url.pathname.endsWith('/board'))
        return json({ versions: [], gates: [], requirements: [], blockers: [] })
      return page(url, init, 'empty')
    })
    const guest = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(guest.text()).toContain('请项目经理建一个版本。'))
    expect(guest.find('a[href="/projects/shop/versions?create=1"]').exists()).toBe(false)
    guest.unmount()
  })

  it('shows project health, and hides it when the project has none', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') {
        return json({
          ...project,
          health: 'red',
          healthReasons: ['dependency_overdue', 'severity_1'],
        })
      }
      return page(url, init, 'data')
    })
    const red = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(red.get('[data-testid="board-health"]').text()).toContain('红'))
    const health = red.get('[data-testid="board-health"]')
    expect(health.text()).toContain('健康度')
    expect(health.text()).toContain('外部依赖逾期')
    expect(health.text()).toContain('有未关闭的 1 级缺陷')
    expect(health.find('.bg-danger').exists()).toBe(true)
    expect(red.find('[data-testid="board-health-reasons"]').exists()).toBe(true)
    red.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') {
        return json({ ...project, health: 'green', healthReasons: [] })
      }
      return page(url, init, 'data')
    })
    const green = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(green.get('[data-testid="board-health"]').text()).toContain('绿'))
    expect(green.find('[data-testid="board-health-reasons"]').exists()).toBe(false)
    expect(green.get('[data-testid="board-health"]').find('.bg-success').exists()).toBe(true)
    green.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop') {
        return json({ ...project, status: 'paused', health: '' })
      }
      return page(url, init, 'data')
    })
    const paused = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(paused.text()).toContain('REQ-001'))
    expect(paused.find('[data-testid="board-health"]').exists()).toBe(false)
    paused.unmount()
  })

  it('counts a dependency linked from an open blocker only once', async () => {
    const linked = [
      '00000000-0000-0000-0000-000000000071',
      '00000000-0000-0000-0000-000000000072',
      '00000000-0000-0000-0000-000000000073',
      '00000000-0000-0000-0000-000000000074',
    ]
    const counted = {
      ...board,
      blockers: linked.map((id, index) => ({
        id: `00000000-0000-0000-0000-00000000008${index}`,
        summary: `阻塞 ${index + 1}`,
        waitingOn: '对方',
        status: 'open',
        startedOn: '2026-11-20',
        requirements: ['REQ-001'],
        dependencyId: id,
      })),
      dependencies: [
        ...linked.map((id, index) => ({
          ...board.dependencies[0],
          id,
          name: `依赖 ${index + 1}`,
        })),
        { ...board.dependencies[0], id: '00000000-0000-0000-0000-000000000075', name: '没人挡住' },
      ],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json(counted)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('阻塞 4 · 另有外部依赖 1'))
    const blockerLinks = wrapper.findAll('[data-testid="blocker-link"]')
    expect(blockerLinks).toHaveLength(4)
    expect(blockerLinks[0]?.attributes('href')).toBe('/projects/shop/blockers')
    expect(blockerLinks[0]?.text()).toContain('阻塞 1')
    expect(wrapper.text()).not.toContain('阻塞 4 · 另有外部依赖 5')
    const card = wrapper.find('a[href="/projects/shop/dependencies?open=1"]')
    expect(card.exists()).toBe(true)
    expect(card.text()).toContain('5')
    expect(card.text()).not.toContain('9')
    wrapper.unmount()
  })

  it('registers a requirement without empty filler fields', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST') bodies.push(posted(init))
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(wrapper.findAll('button').some((button) => button.text().trim() === '登记需求')).toBe(
        true,
      ),
    )
    const open = wrapper.findAll('button').find((button) => button.text().trim() === '登记需求')
    await open?.trigger('click')
    await vi.waitFor(() => wrapper.get('#req-name'))
    await wrapper.get('#req-name').setValue('换货')
    await wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(bodies.some((body) => body.includes('换货'))).toBe(true))
    const sent = JSON.parse(bodies.find((body) => body.includes('换货')) ?? '{}') as Record<
      string,
      unknown
    >
    expect(sent).not.toHaveProperty('docPath')
    expect(sent).not.toHaveProperty('ownerId')
    expect(sent).not.toHaveProperty('pool')
    expect(sent.version).toBe('v1.0')
    wrapper.unmount()
  })

  it('asks how to join a version that has passed the requirement gate', async () => {
    const bodies: string[] = []
    const passed = {
      ...board,
      version: { ...version, requirementPassed: true },
      versions: [
        { ...version, requirementPassed: true },
        { ...nextVersion, requirementPassed: false },
      ],
      gates: gates.map((gate) =>
        gate.phase === 'requirement' ? { ...gate, status: 'passed', appended: 1 } : gate,
      ),
      requirements: [{ ...board.requirements[0], appended: true, appendReason: '客户临时加的' }],
    }
    stubFetch((url, init) => {
      if (init?.method === 'POST') bodies.push(posted(init))
      if (url.pathname.endsWith('/board')) return json(passed)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="appended-mark"]').text()).toContain('追加'),
    )
    expect(wrapper.get('[data-testid="appended-mark"]').attributes('title')).toBe('客户临时加的')
    expect(wrapper.get('[data-testid="gate-appended-requirement"]').text()).toContain(
      '另有追加 1 条',
    )
    const open = wrapper.findAll('button').find((button) => button.text().trim() === '登记需求')
    await open?.trigger('click')
    await vi.waitFor(() => wrapper.get('[data-testid="join-choice"]'))
    expect(wrapper.text()).toContain('需求变更：加入本版本')
    expect(wrapper.text()).toContain('新需求：放进需求池或其他版本')
    expect(wrapper.get('[data-testid="join-choice"]').find('input:checked').exists()).toBe(false)
    await wrapper.get('#req-name').setValue('换货')
    const submit = wrapper
      .findAll('button')
      .find(
        (button) => button.text().trim() === '登记需求' && button.attributes('type') === 'submit',
      )
    expect(submit?.attributes('disabled')).toBeDefined()
    wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(bodies.some((body) => body.includes('换货'))).toBe(false)
    const change = wrapper.get('[data-testid="join-choice"]').find('input[value="change"]')
    await change.setValue(true)
    await flushPromises()
    expect(wrapper.find('#join-reason').exists()).toBe(true)
    expect(submit?.attributes('disabled')).toBeDefined()
    await wrapper.get('#join-reason').setValue('客户要求加进来')
    await flushPromises()
    wrapper
      .get('#req-name')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const sent = JSON.parse(bodies.find((body) => body.includes('换货')) ?? '{}') as Record<
      string,
      unknown
    >
    expect(sent.join).toBe('change')
    expect(sent.reason).toBe('客户要求加进来')
    expect(sent.version).toBe('v1.0')
    wrapper.unmount()
  })

  it('switches version, filters stuck rows, and requests review', async () => {
    const calls: string[] = []
    const bodies: string[] = []
    stubFetch((url, init) => {
      calls.push(`${init?.method ?? 'GET'} ${url.pathname}${url.search}`)
      if (init?.method === 'POST') bodies.push(posted(init))
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))

    const versionSelect = wrapper.findAll('select').find((item) => item.text().includes('v1.1'))
    expect(versionSelect).toBeTruthy()
    await versionSelect!.setValue('v1.1')
    await vi.waitFor(() => expect(calls.some((call) => call.includes('version=v1.1'))).toBe(true))

    const stuck = wrapper.get('input[type="checkbox"]')
    ;(stuck.element as HTMLInputElement).checked = true
    await stuck.trigger('change')
    await vi.waitFor(() => expect(calls.some((call) => call.includes('stuck=1'))).toBe(true))

    const request = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await request?.trigger('click')
    await vi.waitFor(() => wrapper.get('#self-check'))
    expect(wrapper.text()).toContain('申请需求关验收 · v1.0')
    expect(wrapper.get('[data-testid="request-review-submit"]').text()).toContain(
      '申请验收（1 条）',
    )
    await wrapper.get('#self-check').setValue('自查过了')
    await wrapper.get('#shared-links').setValue('https://example.com/req')
    await wrapper
      .get('#self-check')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const sent = JSON.parse(bodies.find((body) => body.includes('requirement')) ?? '{}') as {
      version?: string
      selfCheck?: string
      items?: { requirement: string; links?: string[] }[]
    }
    expect(sent.version).toBe('v1.0')
    expect(sent.selfCheck).toBe('自查过了')
    expect(sent.items?.[0]?.requirement).toBe('REQ-001')
    expect(sent.items?.[0]?.links).toEqual(['https://example.com/req'])
    wrapper.unmount()
  })

  it('blocks the request and links to phase setup when the gate has no approver', async () => {
    const bare = {
      ...board,
      gates: gates.map((item) => ({ ...item, approvers: [] as string[] })),
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json(bare)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('这个阶段还没有验收人。'))
    const link = wrapper.findAll('a').find((item) => item.text() === '去阶段配置')
    expect(link?.attributes('href')).toBe('/projects/shop/settings?tab=phases')
    const request = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await request?.trigger('click')
    await vi.waitFor(() => wrapper.get('[data-testid="request-review-submit"]'))
    expect(wrapper.text()).toContain('需求关还没有验收人。')
    expect(
      wrapper.get('[data-testid="request-review-submit"]').attributes('disabled'),
    ).toBeDefined()
    wrapper.unmount()
  })

  it('requests the checked rows, keeps a per-requirement link, and reminds about resolved bugs', async () => {
    const testing = ['passed', 'passed', 'passed', 'passed', 'in_progress', 'not_started']
    const two = {
      ...board,
      currentPhase: 'testing',
      requirements: [
        { ...board.requirements[0], phases: testing },
        {
          code: 'REQ-002',
          name: '对账',
          phases: testing,
          taskDone: 0,
          taskTotal: 0,
          blocker: '',
        },
      ],
    }
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (init?.method === 'POST') bodies.push(posted(init))
      if (url.pathname.endsWith('/board')) return json(two)
      if (url.pathname.endsWith('/bugs')) {
        return json({
          items: [
            { code: 'BUG-11', requirement: 'REQ-001', title: '小票', status: 'resolved' },
            { code: 'BUG-12', requirement: 'REQ-009', title: '别的', status: 'resolved' },
          ],
          total: 2,
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-002'))
    const request = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await request?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('申请测试关验收 · v1.0'))
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="resolved-bugs"]').text()).toContain(
        'REQ-001 有 1 个已解决未关闭的缺陷（BUG-11），上线前请关闭',
      ),
    )
    expect(wrapper.text()).not.toContain('BUG-12')
    await wrapper.get('[data-testid="request-req-REQ-002"]').setValue(false)
    expect(wrapper.get('[data-testid="request-review-submit"]').text()).toContain(
      '申请验收（1 条）',
    )
    expect(wrapper.get('[data-testid="resolved-bugs"]').text()).toContain('REQ-001')
    await wrapper.get('[data-testid="request-req-REQ-001"]').setValue(false)
    expect(
      wrapper.get('[data-testid="request-review-submit"]').attributes('disabled'),
    ).toBeDefined()
    await wrapper.get('[data-testid="request-req-REQ-001"]').setValue(true)
    await wrapper.get('#shared-links').setValue('https://example.com/all\nhttps://example.com/all')
    await wrapper.get('#links-REQ-001').setValue('https://example.com/one')
    await wrapper.get('#self-check').setValue('回归过了')
    await wrapper
      .get('#self-check')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    const sent = JSON.parse(bodies.find((body) => body.includes('REQ-001')) ?? '{}') as {
      phase?: string
      items?: { requirement: string; links?: string[] }[]
    }
    expect(sent.phase).toBe('testing')
    expect(sent.items?.map((item) => item.requirement)).toEqual(['REQ-001'])
    expect(sent.items?.[0]?.links).toEqual(['https://example.com/all', 'https://example.com/one'])
    wrapper.unmount()
  })

  it('warns before submit when a testing request has missing or unrun cases', async () => {
    const testing = ['passed', 'passed', 'passed', 'passed', 'in_progress', 'not_started']
    const row = (code: string, name: string) => ({
      code,
      name,
      phases: testing,
      taskDone: 0,
      taskTotal: 0,
      blocker: '',
    })
    stubFetch((url) => {
      if (url.pathname.endsWith('/board')) {
        return json({
          ...board,
          currentPhase: 'testing',
          requirements: [row('REQ-001', '收银'), row('REQ-002', '对账'), row('REQ-003', '导出')],
        })
      }
      if (url.pathname.endsWith('/test-gaps')) {
        return json({
          items: [
            { requirement: 'REQ-001', kind: 'none', message: 'REQ-001 没有用例' },
            {
              requirement: 'REQ-002',
              kind: 'not_run',
              count: 2,
              message: 'REQ-002 有 2 条用例还没执行',
            },
          ],
        })
      }
      return page(url, undefined, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-003'))
    const request = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await request?.trigger('click')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="test-gaps"]').text()).toContain('REQ-001 没有用例'),
    )
    const gaps = wrapper.get('[data-testid="test-gaps"]')
    expect(gaps.text()).toContain('REQ-002 有 2 条用例还没执行')
    expect(gaps.text()).not.toContain('REQ-003')
    expect(
      wrapper.get('[data-testid="request-review-submit"]').attributes('disabled'),
    ).toBeUndefined()
    await wrapper.get('[data-testid="request-req-REQ-001"]').setValue(false)
    expect(wrapper.get('[data-testid="test-gaps"]').text()).not.toContain('没有用例')
    expect(wrapper.get('[data-testid="test-gaps"]').text()).toContain('还没执行')
    wrapper.unmount()
  })

  it('stamps only a passed gate and its matrix cell', async () => {
    const passed = {
      ...board,
      gates: gates.map((item) =>
        item.phase === 'requirement' ? { ...item, status: 'passed' } : item,
      ),
      requirements: [{ ...board.requirements[0], phases: ['passed', ...phases.slice(1)] }],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json(passed)
      return page(url, init, 'data')
    })
    const data = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(
        data.get('[data-testid="gate-requirement"]').find('[data-stamp="pass"]').exists(),
      ).toBe(true),
    )
    expect(
      data.get('[data-testid="cell-REQ-001-requirement"]').find('[data-stamp="pass"]').exists(),
    ).toBe(true)
    expect(data.get('[data-testid="gate-prototype"]').find('[data-stamp="pass"]').exists()).toBe(
      false,
    )
    expect(
      data.get('[data-testid="cell-REQ-001-prototype"]').find('[data-stamp="pass"]').exists(),
    ).toBe(false)
    data.unmount()
  })

  it('counts only the requirements that belong to the gate', async () => {
    const counted = {
      ...board,
      gates: gates.map((gate) =>
        gate.phase === 'requirement'
          ? { ...gate, status: 'passed', appended: 2, passed: 6, total: 6 }
          : gate,
      ),
      requirements: [
        board.requirements[0],
        { ...board.requirements[0], code: 'REQ-002', name: '换货', appended: true },
      ],
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json(counted)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="gate-requirement"]').text()).toContain('已通过 6/6'),
    )
    const card = wrapper.get('[data-testid="gate-requirement"]')
    expect(card.text()).toContain('另有追加 2 条')
    expect(card.text()).not.toContain('6/8')
    expect(card.text()).not.toContain('6/2')
    wrapper.unmount()
  })

  it('shows a closed version, hides writes, and skips the approver warning when no phase is current', async () => {
    const closedVersion = { ...version, code: 'v0.9', status: 'closed' }
    const closed = {
      ...board,
      version: closedVersion,
      versions: [closedVersion],
      currentPhase: '',
      gates: gates.map((item) => ({ ...item, approvers: [] as string[], status: 'passed' })),
    }
    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop' || url.pathname === '/api/projects') {
        const row = { ...project, status: 'closed', allowedActions: ['status'] }
        return url.pathname === '/api/projects' ? json({ items: [row], total: 1 }) : json(row)
      }
      if (url.pathname.endsWith('/board')) return json(closed)
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('v0.9'))
    expect(wrapper.get('[data-testid="project-readonly"]').text()).toContain(
      '项目已关闭，只读。要改内容，项目经理先在项目设置里把状态改回进行中。',
    )
    expect(wrapper.get('[data-testid="project-status"]').text()).toBe('已关闭')
    expect(wrapper.text()).not.toContain('这个阶段还没有验收人')
    expect(wrapper.findAll('button').some((button) => button.text() === '申请验收')).toBe(false)
    expect(wrapper.findAll('button').some((button) => button.text() === '登记需求')).toBe(false)
    expect(wrapper.find('a[href="/projects/shop/versions?create=1"]').exists()).toBe(false)
    wrapper.unmount()

    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json({ ...board, currentPhase: '', gates })
      return page(url, init, 'data')
    })
    const open = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(open.text()).toContain('REQ-001'))
    expect(open.text()).not.toContain('这个阶段还没有验收人')
    expect(open.find('[data-testid="project-status"]').exists()).toBe(false)
    expect(open.find('[data-testid="project-readonly"]').exists()).toBe(false)
    open.unmount()

    stubFetch((url, init) => {
      if (url.pathname === '/api/projects/shop' || url.pathname === '/api/projects') {
        const row = { ...project, status: 'paused', allowedActions: ['status'] }
        return url.pathname === '/api/projects' ? json({ items: [row], total: 1 }) : json(row)
      }
      if (url.pathname.endsWith('/board')) {
        return json({ versions: [], gates: [], requirements: [], blockers: [] })
      }
      return page(url, init, 'empty')
    })
    const none = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(none.text()).toContain('这个项目还没有打开的版本。'))
    expect(none.text()).not.toContain('先建一个版本')
    expect(none.text()).not.toContain('请项目经理建一个版本')
    expect(none.get('[data-testid="project-readonly"]').text()).toContain('项目已暂停，只读')
    expect(none.get('[data-testid="project-status"]').text()).toBe('已暂停')
    expect(none.find('a[href="/projects/shop/versions?create=1"]').exists()).toBe(false)
    none.unmount()
  })

  it('writes the prototype-link refusal under the link that was rejected', async () => {
    const sentence =
      '原型预览地址会过期，不能当产物链接。评审页会列出当前的原型版本；要指到某一页，在自查说明里写页面名。'
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/reviews') && init?.method === 'POST') {
        return json(
          {
            error: {
              code: 'VALIDATION_FAILED',
              message: 'check the fields',
              details: [
                {
                  location: 'body.items[0].links[0]',
                  message: '原型预览地址会过期，不能当产物链接',
                },
              ],
            },
          },
          422,
        )
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    const request = wrapper.findAll('button').find((button) => button.text() === '申请验收')
    await request?.trigger('click')
    await vi.waitFor(() => wrapper.get('#shared-links'))
    await wrapper.get('#shared-links').setValue('https://prototype.example/preview/shop')
    await wrapper
      .get('#shared-links')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="preview-link-error"]').text()).toBe(sentence),
    )
    const shared = wrapper.get('#shared-links').element.parentElement
    expect(shared?.textContent).toContain(sentence)
    await wrapper.get('#shared-links').setValue('https://example.com/notes')
    await flushPromises()
    expect(wrapper.find('[data-testid="preview-link-error"]').exists()).toBe(false)
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/reviews') && init?.method === 'POST') {
        return json(
          {
            error: {
              code: 'VALIDATION_FAILED',
              message: 'check the fields',
              details: [
                {
                  location: 'body.items[0].links[0]',
                  message: '原型预览地址会过期，不能当产物链接',
                },
              ],
            },
          },
          422,
        )
      }
      return page(url, init, 'data')
    })
    const english = await mountApp('/projects/shop')
    try {
      await vi.waitFor(() => expect(english.text()).toContain('REQ-001'))
      const again = english.findAll('button').find((button) => button.text() === 'Request review')
      await again?.trigger('click')
      await vi.waitFor(() => english.get('#shared-links'))
      await english.get('#shared-links').setValue('https://prototype.example/preview/shop')
      await english
        .get('#shared-links')
        .element.closest('form')
        ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
      await flushPromises()
      await vi.waitFor(() =>
        expect(english.get('[data-testid="preview-link-error"]').text()).toContain(
          'A prototype preview link expires',
        ),
      )
    } finally {
      english.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('hides rows that belong to someone else', async () => {
    const rows = [
      { ...board.requirements[0], ownerId: 'owner-a', ownerName: '林夏' },
      {
        code: 'REQ-002',
        name: '换货',
        phases,
        taskDone: 0,
        taskTotal: 0,
        blocker: '',
        ownerId: 'owner-b',
        ownerName: '严川',
      },
    ]
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json({ ...board, requirements: rows })
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('换货'))
    await wrapper.get('select[name="owner"]').setValue('owner-a')
    await flushPromises()
    expect(wrapper.text()).toContain('退货')
    expect(wrapper.text()).not.toContain('换货')
    expect(wrapper.get('select[name="owner"]').attributes('aria-label')).toBe('负责人')
    wrapper.unmount()

    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/projects/shop')
    try {
      await vi.waitFor(() =>
        expect(english.get('select[name="owner"]').attributes('aria-label')).toBe('Owner'),
      )
    } finally {
      english.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })

  it('clips the matrix name, owner, and blocker on one line', async () => {
    const name = '这是一条很长的需求名称用来检查单行省略'
    const owner = '林夏和一位名字比较长的同事'
    const blocker = '等接口文档到了才能继续联调，摘要不要一个字一行'
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) {
        return json({
          ...board,
          requirements: [{ ...board.requirements[0], name, ownerName: owner, blocker }],
        })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.get('[data-testid="matrix-name"]').text()).toBe(name))
    const nameCell = wrapper.get('[data-testid="matrix-name"]')
    const ownerCell = wrapper.get('[data-testid="matrix-owner"]')
    const blockerCell = wrapper.get('[data-testid="matrix-blocker"]')
    expect(nameCell.attributes('title')).toBe(name)
    expect(ownerCell.attributes('title')).toBe(owner)
    expect(blockerCell.attributes('title')).toBe(blocker)
    for (const cell of [nameCell, ownerCell, blockerCell]) {
      expect(cell.classes()).toContain('cell-clip')
    }
    expect(nameCell.classes()).toContain('board-name-clip')
    const css = readFileSync(resolve('src/styles/main.css'), 'utf8')
    const matrix = css.slice(css.indexOf('.board-matrix {'))
    expect(matrix).toContain('white-space: nowrap;')
    expect(matrix).toContain('text-overflow: ellipsis;')
    expect(matrix).toContain('max-width: 16rem;')
    expect(matrix).toContain('width: 13%;')
    wrapper.unmount()
  })

  it('shows short English phase headers and the full name on hover and for reading', async () => {
    stubFetch((url, init) => page(url, init, 'data'))
    localStorage.setItem('guanka.locale', 'en')
    const english = await mountApp('/projects/shop')
    try {
      await vi.waitFor(() => expect(english.text()).toContain('REQ-001'))
      const heads = english.findAll('th.board-phase')
      expect(heads.map((head) => head.text())).toEqual(['Req', 'Pro', 'Des', 'Dev', 'Test', 'Rel'])
      expect(heads.map((head) => head.attributes('title'))).toEqual([
        'Requirements',
        'Prototype',
        'Design',
        'Development',
        'Testing',
        'Release',
      ])
      expect(heads.map((head) => head.attributes('aria-label'))).toEqual([
        'Requirements',
        'Prototype',
        'Design',
        'Development',
        'Testing',
        'Release',
      ])
    } finally {
      english.unmount()
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }

    stubFetch((url, init) => page(url, init, 'data'))
    const chinese = await mountApp('/projects/shop')
    try {
      await vi.waitFor(() => expect(chinese.text()).toContain('REQ-001'))
      const heads = chinese.findAll('th.board-phase')
      expect(heads.map((head) => head.text())).toEqual([
        '需求',
        '原型',
        '方案',
        '开发',
        '测试',
        '上线',
      ])
      expect(heads.map((head) => head.attributes('title'))).toEqual([
        '需求',
        '原型',
        '方案',
        '开发',
        '测试',
        '上线',
      ])
    } finally {
      chinese.unmount()
    }
  })

  it('shows overdue and the next milestone, and hides the block when there are none', async () => {
    const milestones = {
      overdue: [
        {
          id: '00000000-0000-0000-0000-0000000000c1',
          code: 'M1',
          name: '功能冻结',
          date: '2026-12-01',
          days: 6,
          done: 1,
          linked: 2,
        },
      ],
      next: {
        id: '00000000-0000-0000-0000-0000000000c2',
        code: 'M2',
        name: '试营业',
        date: '2026-12-20',
        days: 13,
        done: 0,
        linked: 1,
      },
    }
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) return json({ ...board, milestones })
      return page(url, init, 'data')
    })
    const shown = await mountApp('/projects/shop')
    await vi.waitFor(() =>
      expect(shown.get('[data-testid="board-milestones"]').text()).toContain('功能冻结'),
    )
    const block = shown.get('[data-testid="board-milestones"]')
    expect(block.text()).toContain('逾期 6 天')
    expect(block.find('.text-danger').text()).toContain('M1')
    expect(block.text()).toContain('试营业')
    expect(block.text()).toContain('2026-12-20')
    expect(block.text()).toContain('还有 13 天')
    expect(block.text()).toContain('关联任务 0/1')
    expect(block.get('a').attributes('href')).toBe('/projects/shop/plan?version=v1.0')
    expect(block.get('a').text()).toContain('查看进度计划')
    shown.unmount()

    stubFetch((url, init) => page(url, init, 'data'))
    const hidden = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(hidden.text()).toContain('REQ-001'))
    expect(hidden.find('[data-testid="board-milestones"]').exists()).toBe(false)
    hidden.unmount()
  })

  it('counts version-level tasks that are not done', async () => {
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/board')) {
        return json({ ...board, versionTaskDone: 1, versionTaskTotal: 2 })
      }
      return page(url, init, 'data')
    })
    const wrapper = await mountApp('/projects/shop')
    await vi.waitFor(() => expect(wrapper.text()).toContain('未完成任务'))
    const label = wrapper.findAll('.metric-label').find((item) => item.text() === '未完成任务')
    expect(label?.element.nextElementSibling?.textContent?.trim()).toBe('2')
    wrapper.unmount()
  })
})

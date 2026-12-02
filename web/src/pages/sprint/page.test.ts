import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}
const sprint = {
  id: '00000000-0000-0000-0000-0000000000s1',
  code: 'S1',
  name: '第一周',
  goal: '退货',
  version: 'v1.0',
  status: 'active',
  startsOn: '2026-11-29',
  endsOn: '2026-12-05',
  done: 1,
  total: 2,
  estimateHours: 5,
  rowVersion: 2,
  reviewNotes: '',
  wentWell: '',
  improve: '',
  actions: '补退货说明',
}
const plan = {
  estimateHours: 5,
  people: ['开发'],
  unscheduled: [
    {
      id: '00000000-0000-0000-0000-0000000000t2',
      kind: 'task',
      code: 'T2',
      name: '还没做',
      status: 'not_started',
    },
  ],
  scheduled: [
    {
      id: '00000000-0000-0000-0000-0000000000t1',
      kind: 'task',
      code: 'T1',
      name: '做完了',
      status: 'pending_review',
      requirement: 'REQ-001',
      requirementName: '退货',
    },
  ],
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('sprint page', () => {
  it('adds a task from the plan and shows the burndown', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.endsWith('/burndown')) {
        return json([{ day: '2026-11-29', remainingTasks: 2, remainingHours: 5 }])
      }
      if (url.pathname.endsWith('/review')) {
        return json({ tasks: plan.scheduled, bugs: [], phases: [], notes: '' })
      }
      if (url.pathname.endsWith('/items') && init?.method === 'POST') return json(plan)
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还没做'))
    expect(wrapper.get('h1').text()).toContain('v1.0 S1')
    expect(wrapper.text()).toContain('REQ-001/T1 做完了')
    expect(wrapper.get('[title="退货"]').text()).toContain('REQ-001/T1 做完了')
    expect(wrapper.text()).toContain('开发')
    const box = wrapper.get('input[name="add-00000000-0000-0000-0000-0000000000t2"]')
    await box.setValue(true)
    const add = wrapper.findAll('button').find((button) => button.text() === '加入迭代')
    await add?.trigger('click')
    await flushPromises()
    const fetchMock = vi.mocked(fetch)
    expect(
      fetchMock.mock.calls.some((call) => {
        const input = call[0]
        const url = input instanceof Request ? input.url : String(input)
        return url.endsWith('/items')
      }),
    ).toBe(true)

    const board = wrapper.findAll('button').find((button) => button.text() === '看板')
    await board?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001/T1 做完了'))
    const review = wrapper.findAll('button').find((button) => button.text() === '评审')
    await review?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001/T1 做完了'))

    const chart = wrapper.findAll('button').find((button) => button.text() === '燃尽')
    await chart?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.find('svg').exists()).toBe(true))
  })

  it('asks for every ready requirement of the phase', async () => {
    const bodies: string[] = []
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.endsWith('/burndown')) return json([])
      if (url.pathname.endsWith('/review') && init?.method === 'POST') {
        bodies.push(typeof init.body === 'string' ? init.body : '')
        return json({ id: '00000000-0000-0000-0000-000000000030' })
      }
      if (url.pathname.endsWith('/reviews') && init?.method === 'POST') {
        bodies.push(typeof init.body === 'string' ? init.body : '')
        return json({ id: '00000000-0000-0000-0000-000000000030' })
      }
      if (/\/reviews\/[0-9a-f-]+$/.test(url.pathname)) {
        return json({
          id: '00000000-0000-0000-0000-000000000030',
          version: 'v1.0',
          phase: 'testing',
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
      if (url.pathname.endsWith('/review')) {
        return json({
          tasks: [],
          bugs: [],
          notes: '',
          phases: [
            { requirement: 'REQ-001', name: '退货', phase: 'testing', ready: true },
            { requirement: 'REQ-002', name: '对账', phase: 'testing', ready: true },
            { requirement: 'REQ-003', name: '夜班', phase: 'development', ready: true },
          ],
        })
      }
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(
      '/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1?tab=review',
    )
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001'))
    expect(wrapper.text()).not.toContain('申请验收（')
    const devAsk = wrapper
      .findAll('button')
      .find((button) => button.text() === '申请开发关验收（1 条）')
    expect(devAsk).toBeTruthy()
    const ask = wrapper
      .findAll('button')
      .find((button) => button.text() === '申请测试关验收（2 条）')
    await ask?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('申请测试关验收 · v1.0'))
    const form = wrapper.get('[data-testid="request-review"]')
    expect(form.text()).toContain('REQ-001')
    expect(form.text()).toContain('REQ-002')
    expect(form.text()).not.toContain('REQ-003')
    await wrapper.get('[data-testid="request-review-submit"]').trigger('click')
    await flushPromises()
    const sent = JSON.parse(bodies[0] ?? '{}') as {
      selfCheck?: string
      items?: { requirement: string }[]
    }
    expect(sent.selfCheck).toBeUndefined()
    expect(sent.items?.map((item) => item.requirement)).toEqual(['REQ-001', 'REQ-002'])
    await vi.waitFor(() => expect(wrapper.text()).toContain('阶段验收'))
    wrapper.unmount()
  })

  it('marks a blocked unscheduled task and still lets it be added', async () => {
    const blockedPlan = {
      ...plan,
      unscheduled: [
        plan.unscheduled[0],
        {
          id: '00000000-0000-0000-0000-0000000000t9',
          kind: 'task',
          code: 'T9',
          name: '被挡住',
          status: 'not_started',
          requirement: 'REQ-009',
          blocked: true,
          blockReason: '等对方接口',
        },
      ],
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(blockedPlan)
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('被挡住'))
    expect(wrapper.text().indexOf('还没做')).toBeLessThan(wrapper.text().indexOf('被挡住'))
    const mark = wrapper.get('[data-status="blocked"]')
    expect(mark.text()).toContain('阻塞')
    expect(mark.attributes('title')).toBe('等对方接口')
    const box = wrapper.get('input[name="add-00000000-0000-0000-0000-0000000000t9"]')
    expect((box.element as HTMLInputElement).disabled).toBe(false)
    wrapper.unmount()
  })

  it('defaults the close dialog to the next planned sprint', async () => {
    const openPlan = {
      ...plan,
      scheduled: [
        ...plan.scheduled,
        {
          id: '00000000-0000-0000-0000-0000000000t3',
          kind: 'task',
          code: 'T3',
          name: '还在做',
          status: 'in_progress',
        },
      ],
    }
    const next = {
      ...sprint,
      id: '00000000-0000-0000-0000-0000000000s2',
      code: 'S2',
      name: '第二周',
      status: 'planning',
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(openPlan)
      if (url.pathname === '/api/projects/shop/sprints')
        return json({ items: [sprint, next], total: 2 })
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还在做'))
    const open = wrapper.findAll('button').find((button) => button.text() === '结束迭代')
    await open?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('移到下一个迭代 S2（第二周）'))
    expect(
      (wrapper.get('input[name="move"][value="next"]').element as HTMLInputElement).checked,
    ).toBe(true)
    expect(wrapper.text()).toContain('移回未排期')
    wrapper.unmount()
  })

  it('defaults the close dialog to unscheduled and names the sprint it would create', async () => {
    const openPlan = {
      ...plan,
      scheduled: [
        {
          id: '00000000-0000-0000-0000-0000000000t3',
          kind: 'task',
          code: 'T3',
          name: '还在做',
          status: 'in_progress',
        },
      ],
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(openPlan)
      if (url.pathname === '/api/projects/shop/sprints') return json({ items: [sprint], total: 1 })
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('还在做'))
    const open = wrapper.findAll('button').find((button) => button.text() === '结束迭代')
    await open?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('移到新迭代 S2（会自动新建）'))
    expect(
      (wrapper.get('input[name="move"][value="unscheduled"]').element as HTMLInputElement).checked,
    ).toBe(true)
    expect(
      (wrapper.get('input[name="move"][value="next"]').element as HTMLInputElement).checked,
    ).toBe(false)
    wrapper.unmount()
  })
})

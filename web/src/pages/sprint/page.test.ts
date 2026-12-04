import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '@/i18n'
import { json, me, mountApp, stubFetch } from '@/test/mount'
import sprintText from './i18n'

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
    expect(wrapper.get('h1').text()).toBe('v1.0 S1 第一周')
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
    await vi.waitFor(() => {
      expect(wrapper.get('a[href*="view=board"]').attributes('href')).toContain(
        'sprint=00000000-0000-0000-0000-0000000000s1',
      )
    })
    const review = wrapper.findAll('button').find((button) => button.text() === '评审')
    await review?.trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('REQ-001/T1 做完了'))

    const chart = wrapper.findAll('button').find((button) => button.text() === '燃尽')
    await chart?.trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(wrapper.find('svg').exists()).toBe(true))
    const point = wrapper.get('[data-testid="burndown-point"]')
    expect(point.attributes('r')).toBe('4')
    expect(point.get('title').text()).toBe('11-29 剩余 2')
    expect(wrapper.get('[data-testid="burndown-start"]').text()).toBe('11-29')
    expect(wrapper.get('[data-testid="burndown-end"]').text()).toBe('12-05')
    expect(wrapper.get('[data-testid="burndown-max"]').text()).toBe('2')
    expect(wrapper.get('[data-testid="burndown-zero"]').text()).toBe('0')
    expect(wrapper.get('[data-testid="burndown-last"]').text()).toBe('2')
    expect(wrapper.get('[data-testid="burndown-note"]').text()).toBe(
      '剩余任务是还没验收的任务，已完成、在等验收的也算。',
    )
    expect(wrapper.get('[data-testid="burndown-tasks"]').classes()).toContain('pressable')
    expect(wrapper.get('[data-testid="burndown-tasks"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="burndown-hours"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="burndown-tasks"]').classes()).not.toContain('bg-primary')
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
    expect(wrapper.get('[data-testid="sprint-close-lead"]').text()).toBe('没做完的工作要一起移走。')
    expect(wrapper.text()).not.toContain('没有要移走的工作。')
    expect(wrapper.text()).toContain('另有 1 条已完成、在等验收，留在本迭代。')
    expect(wrapper.text()).toContain('还在做')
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
    expect(wrapper.text()).not.toContain('在等验收')
    wrapper.unmount()
  })

  it('keeps tasks waiting for acceptance even when nothing else is unfinished', async () => {
    const waiting = {
      ...plan,
      scheduled: [
        ...plan.scheduled,
        {
          id: '00000000-0000-0000-0000-0000000000b1',
          kind: 'bug',
          code: 'B1',
          name: '不算缺陷',
          status: 'resolved',
        },
      ],
    }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(waiting)
      if (url.pathname === '/api/projects/shop/sprints') return json({ items: [sprint], total: 1 })
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('做完了'))
    const open = wrapper.findAll('button').find((button) => button.text() === '结束迭代')
    await open?.trigger('click')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="sprint-waiting"]').text()).toBe(
        '另有 1 条已完成、在等验收，留在本迭代。',
      ),
    )
    expect(wrapper.get('[data-testid="sprint-close-lead"]').text()).toBe('没有要移走的工作。')
    expect(wrapper.text()).not.toContain('没做完的工作要一起移走。')
    expect(wrapper.get('[role="dialog"]').find('ul').exists()).toBe(false)
    expect(wrapper.find('input[name="move"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('writes the sprint once when its name matches its code', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.includes('/sprints/')) return json({ ...sprint, name: 'S1' })
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.get('h1').text()).toBe('v1.0 S1'))
    expect(wrapper.get('h1').text()).not.toContain('S1 S1')
    wrapper.unmount()
  })

  it('names the next sprint once when its name matches its code', async () => {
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
    const next = {
      ...sprint,
      id: '00000000-0000-0000-0000-0000000000s2',
      code: 'S2',
      name: 'S2',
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
    await vi.waitFor(() => expect(wrapper.text()).toContain('移到下一个迭代 S2'))
    expect(wrapper.text()).not.toContain('移到下一个迭代 S2（S2）')
    wrapper.unmount()
  })

  it('marks a blocked task already in the sprint', async () => {
    const blockedPlan = {
      ...plan,
      scheduled: [
        {
          id: '00000000-0000-0000-0000-0000000000t4',
          kind: 'task',
          code: 'T4',
          name: '能做',
          status: 'in_progress',
          requirement: 'REQ-004',
        },
        {
          id: '00000000-0000-0000-0000-0000000000b2',
          kind: 'bug',
          code: 'B2',
          name: '算错了',
          status: 'active',
          blocked: true,
          blockReason: '不该标',
        },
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
    const column = wrapper.findAll('section').find((section) => section.text().includes('本迭代'))
    expect(column).toBeTruthy()
    const marks = column!.findAll('[data-status="blocked"]')
    expect(marks).toHaveLength(1)
    expect(marks[0]?.text()).toContain('阻塞')
    expect(marks[0]?.attributes('title')).toBe('等对方接口')
    expect(column!.text().indexOf('能做')).toBeLessThan(column!.text().indexOf('被挡住'))
    wrapper.unmount()
  })

  it('places burndown snapshots on their dates and switches to hours', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.endsWith('/burndown')) {
        return json([
          { day: '2026-12-10', remainingTasks: 1, remainingHours: 2 },
          { day: '2026-11-20', remainingTasks: 6, remainingHours: 9 },
          { day: '2026-12-01', remainingTasks: 3, remainingHours: 4 },
        ])
      }
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(
      '/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1?tab=burndown',
    )
    await vi.waitFor(() =>
      expect(wrapper.findAll('[data-testid="burndown-point"]')).toHaveLength(3),
    )
    const points = wrapper.findAll('[data-testid="burndown-point"]')
    const xs = points.map((point) => Number(point.attributes('cx')))
    expect(xs[0]).toBeLessThan(xs[1] ?? 0)
    expect(xs[1]).toBeLessThan(xs[2] ?? 0)
    expect(wrapper.get('[data-testid="burndown-start"]').text()).toBe('11-20')
    expect(wrapper.get('[data-testid="burndown-end"]').text()).toBe('12-10')
    expect(points[0]?.get('title').text()).toBe('11-20 剩余 6')
    expect(points[2]?.get('title').text()).toBe('12-10 剩余 1')
    expect(wrapper.get('[data-testid="burndown-last"]').text()).toBe('1')
    const hours = wrapper.get('[data-testid="burndown-hours"]')
    expect(hours.classes()).not.toContain('bg-primary')
    await hours.trigger('click')
    expect(wrapper.get('[data-testid="burndown-hours"]').classes()).toContain('pressable')
    expect(wrapper.get('[data-testid="burndown-hours"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="burndown-tasks"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="burndown-hours"]').classes()).not.toContain('bg-primary')
    expect(wrapper.get('[data-testid="burndown-tasks"]').classes()).not.toContain('bg-primary')
    expect(wrapper.get('[data-testid="burndown-point"]').get('title').text()).toBe(
      '11-20 剩余 9 小时',
    )
    expect(wrapper.get('[data-testid="burndown-note"]').text()).toBe('剩余工时按还没验收的任务算。')
    wrapper.unmount()
  })

  it('names done tasks the same way as the task status', () => {
    expect(sprintText['zh-CN'].waiting).toBe('另有 {count} 条已完成、在等验收，留在本迭代。')
    expect(sprintText['zh-CN'].noteTasks).toBe('剩余任务是还没验收的任务，已完成、在等验收的也算。')
    expect(sprintText['zh-CN'].noteHours).toBe('剩余工时按还没验收的任务算。')
    expect(sprintText.en.waiting).toContain('Done')
    expect(sprintText.en.noteTasks).toContain('Done')
    expect(sprintText.en.noteHours).toBe('Hours left count tasks that have not been accepted.')
    expect(sprintText.en.closeNothing).toBe('There is no work to move.')
  })

  it('says nothing has to move when the sprint has no unfinished work', async () => {
    const clear = { ...plan, unscheduled: [], scheduled: [] }
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(clear)
      if (url.pathname === '/api/projects/shop/sprints') return json({ items: [sprint], total: 1 })
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(wrapper.text()).toContain('结束迭代'))
    const open = wrapper.findAll('button').find((button) => button.text() === '结束迭代')
    await open?.trigger('click')
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="sprint-close-lead"]').text()).toBe('没有要移走的工作。'),
    )
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).not.toContain('没做完的工作要一起移走。')
    expect(dialog.text()).not.toContain('在等验收')
    expect(dialog.find('ul').exists()).toBe(false)
    expect(dialog.find('input[name="move"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('skips the hours chart when no task has an estimate and marks one zero when no tasks remain', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.endsWith('/burndown')) {
        return json([
          { day: '2026-12-01', remainingTasks: 0, remainingHours: 0 },
          { day: '2026-12-03', remainingTasks: 0, remainingHours: 0 },
        ])
      }
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(
      '/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1?tab=burndown',
    )
    await vi.waitFor(() =>
      expect(wrapper.find('[data-testid="burndown-frame"]').exists()).toBe(true),
    )
    expect(wrapper.find('[data-testid="burndown-max"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="burndown-zero"]').text()).toBe('0')
    expect(wrapper.get('[data-testid="burndown-note"]').text()).toBe(
      '剩余任务是还没验收的任务，已完成、在等验收的也算。',
    )
    await wrapper.get('[data-testid="burndown-hours"]').trigger('click')
    expect(wrapper.find('[data-testid="burndown-frame"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="burndown-no-hours"]').text()).toBe(
      '这个迭代的任务没有填预计工时，没有工时燃尽。',
    )
    expect(wrapper.get('[data-testid="burndown-tasks"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="burndown-hours"]').attributes('aria-pressed')).toBe('true')
    wrapper.unmount()
  })

  it('draws the burndown across the width of its card', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private cb: ResizeObserverCallback) {}
        observe(target: Element) {
          this.cb(
            [
              {
                target,
                contentRect: {
                  x: 0,
                  y: 0,
                  top: 0,
                  left: 0,
                  bottom: 160,
                  right: 800,
                  width: 800,
                  height: 160,
                  toJSON() {
                    return {}
                  },
                },
              } as ResizeObserverEntry,
            ],
            this as unknown as ResizeObserver,
          )
        }
        unobserve() {}
        disconnect() {}
      },
    )
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/plan')) return json(plan)
      if (url.pathname.endsWith('/burndown')) {
        return json([
          { day: '2026-11-29', remainingTasks: 4, remainingHours: 6 },
          { day: '2026-12-05', remainingTasks: 1, remainingHours: 2 },
        ])
      }
      if (url.pathname.includes('/sprints/')) return json(sprint)
      return json({ items: [], total: 0 })
    })
    const wrapper = await mountApp(
      '/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1?tab=burndown',
    )
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="burndown-frame"] svg').attributes('viewBox')).toBe(
        '0 0 800 160',
      ),
    )
    expect(wrapper.get('[data-testid="burndown-frame"] svg').attributes('height')).toBe('160')
    const start = Number(wrapper.get('[data-testid="burndown-start"]').attributes('x'))
    const end = Number(wrapper.get('[data-testid="burndown-end"]').attributes('x'))
    expect(start).toBeGreaterThanOrEqual(0)
    expect(start).toBeLessThan(end)
    expect(end).toBeGreaterThan(320)
    expect(end).toBeLessThan(800)
    const last = Number(wrapper.get('[data-testid="burndown-last"]').attributes('x'))
    expect(last).toBeGreaterThanOrEqual(0)
    expect(last).toBeLessThan(800)
    expect(wrapper.get('[data-testid="burndown-point"]').attributes('r')).toBe('4')
    expect(wrapper.get('[data-testid="burndown-last"]').attributes('font-size')).toBe('12')
    wrapper.unmount()
  })

  it('joins the people on the plan with the locale separator', async () => {
    const two = { ...plan, people: ['开发', '林夏'] }
    function stub() {
      stubFetch((url) => {
        if (url.pathname === '/api/auth/me') return json(me)
        if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
        if (url.pathname === '/api/projects/shop') return json(project)
        if (url.pathname.endsWith('/plan')) return json(two)
        if (url.pathname.includes('/sprints/')) return json(sprint)
        return json({ items: [], total: 0 })
      })
    }
    stub()
    const zh = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
    await vi.waitFor(() => expect(zh.text()).toContain('开发、林夏'))
    zh.unmount()

    localStorage.setItem('guanka.locale', 'en')
    i18n.global.locale.value = 'en'
    try {
      stub()
      const en = await mountApp('/projects/shop/sprints/00000000-0000-0000-0000-0000000000s1')
      await vi.waitFor(() => expect(en.text()).toContain('开发, 林夏'))
      expect(en.text()).not.toContain('开发、林夏')
      en.unmount()
    } finally {
      localStorage.clear()
      i18n.global.locale.value = 'zh-CN'
    }
  })
})

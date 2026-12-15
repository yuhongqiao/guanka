import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { json, me, mountApp, stubFetch } from '@/test/mount'

const project = {
  id: '00000000-0000-0000-0000-000000000010',
  code: 'shop',
  name: '门店',
  myRole: 'manager',
}

const task = {
  id: '00000000-0000-0000-0000-000000000021',
  code: 'T1',
  ref: 'REQ-001/T1',
  name: '结账',
  phase: 'development',
  status: 'in_progress',
  doneWhen: '能结账',
  evidence: '',
  rowVersion: 2,
  requirement: 'REQ-001',
  version: 'v1.0',
  sprint: 'S1',
  assigneeName: '开发',
  priority: 1,
  dueOn: '2000-01-01',
  estimateHours: 8,
  spentHours: 2,
  remainingHours: 6,
  overdue: true,
  allowedActions: ['assign', 'edit', 'log_effort', 'complete'],
}

const business = {
  id: '00000000-0000-0000-0000-0000000000d2',
  kind: 'human',
  userId: '00000000-0000-0000-0000-0000000000d2',
  name: '甲方业务（虚构）',
  role: 'business',
  status: 'active',
  email: 'biz@example.com',
}

async function click(wrapper: Awaited<ReturnType<typeof mountApp>>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  expect(button, text).toBeTruthy()
  await button!.trigger('click')
  await flushPromises()
}

async function clickFoot(wrapper: Awaited<ReturnType<typeof mountApp>>, text: string) {
  const button = wrapper
    .findAll('[data-overlay] .overlay-foot button')
    .find((item) => item.text() === text)
  expect(button, text).toBeTruthy()
  await button!.trigger('click')
  await flushPromises()
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('task page', () => {
  it('shows the effort log and the plan', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/efforts')) {
        return json([
          {
            id: '00000000-0000-0000-0000-000000000031',
            actorKind: 'human',
            actorName: '开发',
            spentOn: '2026-11-02',
            hours: 2,
            remainingHours: 6,
            note: '写了',
          },
        ])
      }
      if (url.pathname.includes('/tasks/')) return json(task)
      if (url.pathname.endsWith('/members')) return json({ items: [], total: 0 })
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.text()).toContain('结账'))
    expect(page.text()).toContain('能结账')
    expect(page.get('[data-testid="task-sprint"]').text()).toContain('v1.0 S1')
    const requirement = page
      .get('[data-testid="task-facts"]')
      .findAll('div')
      .find((item) => item.get('dt').text() === '需求')
    expect(requirement?.get('a').text()).toBe('REQ-001')
    expect(requirement?.get('a').attributes('href')).toBe('/projects/shop/requirements/REQ-001')
    expect(page.text()).toContain('写了')
    expect(page.text()).toContain('记工时')
    expect(page.text()).toContain('逾期')
    expect(page.get('[data-testid="task-done-when"]').text()).toContain('完成标准')
    expect(page.get('[data-testid="task-done-when"]').text()).toContain('能结账')
    expect(page.get('[data-testid="task-evidence"]').text()).toContain('完成依据')
    expect(page.get('[data-testid="task-evidence"]').text()).toContain('—')
  })

  it('shows both the completion standard and the evidence when they are filled', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) return json({ ...task, evidence: '截图在仓库' })
      return json({ items: [], total: 0 })
    })
    const filled = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() =>
      expect(filled.get('[data-testid="task-evidence"]').text()).toContain('截图在仓库'),
    )
    expect(filled.get('[data-testid="task-done-when"]').text()).toContain('能结账')
    filled.unmount()

    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) return json({ ...task, doneWhen: '', evidence: '' })
      return json({ items: [], total: 0 })
    })
    const empty = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() =>
      expect(empty.get('[data-testid="task-done-when"]').text()).toContain('完成标准'),
    )
    expect(empty.get('[data-testid="task-done-when"]').text()).toContain('—')
    expect(empty.get('[data-testid="task-evidence"]').text()).toContain('完成依据')
    expect(empty.get('[data-testid="task-evidence"]').text()).toContain('—')
    expect(empty.get('[data-testid="task-done-when"]').text()).not.toContain('能结账')
    empty.unmount()
  })

  it('says a business member cannot take a requirement task', async () => {
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/members')) return json({ items: [business], total: 1 })
      if (url.pathname.endsWith('/assign') && init?.method === 'POST') {
        return json(
          {
            error: {
              code: 'ASSIGNEE_CANNOT_WORK',
              message:
                '甲方业务（虚构） has the business role and cannot work on requirement-phase tasks',
              details: [
                { location: 'name', message: '甲方业务（虚构）' },
                { location: 'role', message: 'business' },
                { location: 'phase', message: 'requirement' },
              ],
            },
          },
          409,
        )
      }
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) return json({ ...task, phase: 'requirement' })
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.text()).toContain('结账'))
    await click(page, '指派任务')
    await vi.waitFor(() => expect(page.find('[data-overlay] select').exists()).toBe(true))
    await page.get('[data-overlay] select').setValue(`user:${business.userId}`)
    await clickFoot(page, '指派任务')
    await vi.waitFor(() =>
      expect(page.text()).toContain('甲方业务（虚构）是业务角色，不能做需求阶段的任务'),
    )
    expect(page.text()).not.toContain('甲方业务（虚构）|business|requirement')
    expect(page.text()).not.toContain('has the business role')
    page.unmount()
  })

  it('shows discussion, history, and the facts without edit permission', async () => {
    const calls: string[] = []
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json({ ...project, myRole: 'guest' })
      if (url.pathname.endsWith('/comments') && init?.method === 'POST') {
        calls.push(String(init.body))
        return json({ id: 'c1' })
      }
      if (url.pathname.endsWith('/comments')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) {
        return json({
          items: [
            {
              id: 'a1',
              action: 'task.claimed',
              actorName: '开发助手',
              actorKind: 'agent',
              ownerName: '林夏',
              label: 'T1 结账',
              createdAt: '2026-12-01T00:00:00Z',
              objectType: 'task',
            },
          ],
          total: 1,
        })
      }
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) {
        return json({ ...task, allowedActions: ['cancel'] })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.text()).toContain('结账'))
    expect(page.text()).toContain('讨论')
    expect(page.get('[data-testid="comments-empty"]').text()).toBe('还没有讨论。')
    expect(page.find('[data-testid="comment-body"]').exists()).toBe(false)
    expect(page.get('[data-testid="task-history"]').text()).toContain('AI（开发助手·林夏）')
    expect(page.get('[data-testid="task-history"]').text()).toContain('认领了 T1 结账')
    const facts = page.get('[data-testid="task-facts"]')
    expect(facts.text()).toContain('优先级')
    expect(facts.text()).toContain('1')
    expect(facts.text()).toContain('截止日期')
    expect(facts.text()).toContain('2000-01-01')
    expect(page.find('#plan-priority').exists()).toBe(false)
    const cancel = page.findAll('button').find((item) => item.text() === '取消任务')
    expect(cancel).toBeTruthy()
    page.unmount()
  })

  it('posts a comment on the task', async () => {
    const calls: string[] = []
    stubFetch((url, init) => {
      if (url.pathname.endsWith('/comments') && init?.method === 'POST') {
        calls.push(String(init.body))
        return json({ id: 'c1' })
      }
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/comments')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) return json(task)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.find('[data-testid="comment-body"]').exists()).toBe(true))
    const label = page.get('label[for="task-comment"]')
    expect(label.classes()).toContain('sr-only')
    expect(label.attributes('for')).toBe('task-comment')
    expect(label.text()).toBe('讨论')
    await page.get('[data-testid="comment-body"]').setValue('先看结账')
    page
      .get('[data-testid="comment-body"]')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(calls.length).toBeGreaterThan(0))
    expect(JSON.parse(calls[0] ?? '{}')).toMatchObject({
      target: 'task:00000000-0000-0000-0000-000000000021',
      body: '先看结账',
    })
    page.unmount()
  })

  it('labels a version task with the version, not the requirement', async () => {
    stubFetch((url) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/comments')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/')) {
        return json({ ...task, requirement: '', sprint: '', ref: 'v1.0/T1' })
      }
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.get('[data-testid="task-facts"]').text()).toContain('版本'))
    const facts = page.get('[data-testid="task-facts"]')
    const labels = facts.findAll('dt').map((item) => item.text())
    expect(labels).toContain('版本')
    expect(labels).not.toContain('需求')
    const row = facts.findAll('div').find((item) => item.get('dt').text() === '版本')
    expect(row?.get('dd').text()).toBe('v1.0')
    expect(row?.find('a').exists()).toBe(false)
    page.unmount()
  })

  it('shows the line, the start, and the predecessor links, and saves them', async () => {
    const bodies: string[] = []
    const detailed = {
      ...task,
      line: '收银',
      wbs: '1.2',
      startsOn: '2026-12-08',
      allowedActions: ['edit'],
      predecessors: [
        {
          id: '00000000-0000-0000-0000-0000000000b1',
          ref: 'v1/T1',
          wbs: '1.1',
          name: '结账',
          status: 'in_progress',
          kind: 'fs',
        },
      ],
      successors: [
        {
          id: '00000000-0000-0000-0000-0000000000b3',
          ref: 'v1/T3',
          wbs: '1.3',
          name: '小票',
          status: 'not_started',
          kind: 'ss',
        },
      ],
    }
    stubFetch((url, init) => {
      if (url.pathname === '/api/auth/me') return json(me)
      if (url.pathname === '/api/projects') return json({ items: [project], total: 1 })
      if (url.pathname === '/api/projects/shop') return json(project)
      if (url.pathname.endsWith('/comments')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/activity')) return json({ items: [], total: 0 })
      if (url.pathname.endsWith('/efforts')) return json([])
      if (url.pathname.includes('/tasks/') && init?.method === 'PATCH') {
        bodies.push(String(init.body ?? ''))
        return json(detailed)
      }
      if (url.pathname.includes('/tasks/')) return json(detailed)
      return json({ items: [], total: 0 })
    })
    const page = await mountApp('/projects/shop/tasks/00000000-0000-0000-0000-000000000021')
    await vi.waitFor(() => expect(page.get('[data-testid="task-line"]').text()).toContain('收银'))
    expect(page.get('[data-testid="task-line"]').text()).toContain('1.2')
    const labels = page
      .get('[data-testid="task-facts"]')
      .findAll('dt')
      .map((item) => item.text())
    const start = labels.indexOf('开始日期')
    const due = labels.indexOf('截止日期')
    expect(due).toBe(start + 1)
    expect(labels.indexOf('前置')).toBe(due + 1)
    expect(labels.indexOf('后续')).toBe(due + 2)
    expect(page.get('[data-testid="task-facts"]').text()).toContain('2026-12-08')
    const preds = page.get('[data-testid="task-preds"]')
    expect(preds.text()).toContain('1.1 结账')
    expect(preds.text()).toContain('进行中')
    expect(preds.get('a').attributes('href')).toBe(
      '/projects/shop/tasks/00000000-0000-0000-0000-0000000000b1',
    )
    const succs = page.get('[data-testid="task-succs"]')
    expect(succs.text()).toContain('1.3 小票')
    expect(succs.text()).toContain('待认领')
    expect(succs.get('a').attributes('href')).toBe(
      '/projects/shop/tasks/00000000-0000-0000-0000-0000000000b3',
    )
    await page.get('#plan-start').setValue('2026-12-09')
    await page.get('#plan-preds').setValue('1.1 SS')
    page
      .get('#plan-line')
      .element.closest('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    await vi.waitFor(() => expect(bodies.length).toBeGreaterThan(0))
    expect(JSON.parse(bodies[0] ?? '{}')).toMatchObject({
      line: '收银',
      startsOn: '2026-12-09',
      predecessors: ['1.1 SS'],
    })
    page.unmount()
  })
})
